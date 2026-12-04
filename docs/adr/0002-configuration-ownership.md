# ADR 0002 · Configuration ownership and connector credentials

**Status** Accepted for 0.2.0

A CLI configuration file belongs to the person or system distributing that file. An account profile belongs to one user in one account. An account connector belongs to the account, and individual devices report when they have applied it. These boundaries determine what an apply can change and what a read can prove.

## Configuration files and portable profiles

Render persisted CLI options locally with a Terraform provider function. Its inputs determine the resulting JSON. Rendering performs no device I/O and can run in a pipeline without an Autohand account. The caller decides which file or deployment system owns the result. A project overlay has the trust and precedence rules of the installed CLI. Rendering a document cannot grant project trust.

Represent the service's portable profile catalog as a typed Terraform object. The dotted key on the wire and the type of its scalar value are stable across both HCL representations. Keep the existing JSON attribute for existing configurations and for service catalog additions. Import must recover the stored preferences, and changing the chosen HCL representation must converge without rewriting equivalent remote settings. Devices report their latest configuration snapshot independently. A snapshot is an observation, so a data-source read creates no device acknowledgment.

## Account and member settings

An Autohand account and its policy exist before Terraform starts managing selected settings. Adopt the existing singleton on create, scope mutations to the configured account, and relinquish management on destroy. Deleting a Terraform binding must leave the account and its existing sandbox policy intact. Check plan entitlements and service limits on the server, where they can change between runs.

## Authenticated connectors

The account API returns a credential-presence flag. It keeps the encrypted map when credentials are omitted from PATCH and merges supplied entries on ordinary rotation. A refresh cannot recover individual names or compare secret values. Use a reference to a runtime secret and a rotation version to make a credential change intentional without putting its value in Terraform state.

A connector destination includes its transport, HTTP URL or executable and arguments. Before changing the destination of an authenticated connector, clear credentials on its original destination in a separate apply. The retarget PATCH explicitly clears credentials even when the preceding read reported none. This protects against a credential arriving between the read and write. Attach credentials for the replacement destination after retargeting. A clear removes every stored key. Ordinary rotation retains unspecified keys.

The service has no atomic revision precondition on connector PATCH. Use one writer for a managed connector. Concurrent writers can still lose changes. If a request fails after the server accepts it, refresh and inspect the connector before retrying. The bounded model exercises the case where an outside writer changes the credentials after the provider's observation. [Connector retargeting model](../../spec/ConnectorRetarget.tla)
