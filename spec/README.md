# Model checking Terraform resource updates

`ManagedResource.tla` models one operation against one already tracked account skill or settings profile. An outside writer can edit or remove that record before the snapshot, between the snapshot and the provider's decision, or immediately before the server commits. It can also edit an unrelated skill. That edit leaves the tracked fields unchanged while advancing the library revision.

## Run TLC

Install Java 17 or newer and download the pinned tool. The commands use a temporary directory for the checker and its generated state files. Run them from the repository root. [TLA+ tools v1.7.4](https://github.com/tlaplus/tlaplus/releases/tag/v1.7.4)

```sh
work=$(mktemp -d)
curl --fail --location --output "$work/tla2tools.jar" \
  https://github.com/tlaplus/tlaplus/releases/download/v1.7.4/tla2tools.jar
echo "936a262061c914694dfd669a543be24573c45d5aa0ff20a8b96b23d01e050e88  $work/tla2tools.jar" | shasum -a 256 -c -
(cd spec && java -Xmx256m -XX:+UseParallelGC -cp "$work/tla2tools.jar" tlc2.TLC \
  -workers 1 -metadir "$work/states" -config ManagedResource.cfg ManagedResource)
```

A successful run ends with `Model checking completed. No error has been found.` The checked configuration explores up to two outside writes. This bound covers a value changing away and back, an unrelated revision increment, disappearance after planning, and a lost response following a commit.

## What the properties check

| Property | Operational meaning |
| --- | --- |
| `VerifiedObservation` | A read or idempotent deletion records fields or absence only from the expected scope, including verification with a fresh list after DELETE returns HTTP 404. |
| `PreserveOnError` | A rejected operation or a lost write acknowledgment leaves the prior local value intact. The remote value can already have changed. |
| `SafeWrites` | Both resources require a snapshot of the intended identity with the originally tracked fields. For a skill, the server must also see that same revision and value when it commits. |
| `TypeOK` | Each reachable state has a valid resource kind, operation, observation and revision. |

The profile's revision variable is a model-only event counter. The profile API offers no revision precondition. To see the resulting race, copy the module and config to a temporary directory, remove the `kind = "accountSkill" =>` qualifier **only from `WriteGuard`**, and rerun TLC there. The strengthened property fails for a settings profile. An external write can land after `Snapshot` and before `Commit`. Removing the revision check **only from `Commit`** instead makes the original `SafeWrites` property fail for a skill.

The model starts with an imported or previously created identity. Terraform's schema, HCL decoding, imports, name uniqueness, and profile-default side effects are outside this abstraction. A checked finite state space establishes a property of this protocol model. The Go and Terraform tests cover the implementation and wire contract. [Architecture decision](../docs/adr/0001-resource-identity-and-concurrency.md) · [Implementation and tests](../internal/provider/)

## Changing a connector destination

Run the same TLC command with `-config ConnectorRetarget.cfg ConnectorRetarget`. The model explores an operator changing the destination while another writer attaches or clears credentials between the preflight read and PATCH. `SeparateRemoval` checks that a retarget starts from an observation of absent credentials and does not also attach new ones. `NoForwardedKey` checks that no previous credential remains at the new destination after this PATCH commits. Setting `clearOnWire` to false in the ready branch produces a counterexample. The model allows concurrent changes to the original credentials and makes no general guarantee against lost updates. [Configuration ownership ADR](../docs/adr/0002-configuration-ownership.md)
