-------------------------- MODULE ManagedResource --------------------------
EXTENDS Naturals

\* One invocation on an already tracked resource identity. "original"
\* represents the managed fields in prior state. For profiles, revision is a model-only
\* clock that counts edits.
\* For account skills, it is the API revision. Both start at zero
\* relative to the start of this invocation.
CONSTANT MaxRevision
VARIABLES kind, op, scope, phase, recordValue, revision, observed, expected, local
vars == <<kind, op, scope, phase, recordValue, revision, observed, expected, local>>
Values == {"original", "external", "desired", "absent"}
Operations == {"read", "update", "delete"}
Terminal == {"applied", "observed", "rejected", "uncertain", "alreadyDeleted"}

Kinds == {"accountSkill", "settingsProfile"}

Init ==
    /\ kind \in Kinds
    /\ op \in Operations
    /\ scope \in {"tracked", "foreign"}
    /\ phase = "start"
    /\ recordValue \in Values
    /\ revision = 0
    /\ observed = "unread"
    /\ expected = 0
    /\ local = "original"

\* An unrelated skill edit also advances the library revision. Rewriting the
\* previous value exercises ABA and competition from an unrelated skill.
ExternalEdit ==
    /\ phase \notin Terminal
    /\ revision < MaxRevision
    /\ revision' = revision + 1
    /\ recordValue' \in Values
    /\ UNCHANGED <<kind, op, scope, phase, observed, expected, local>>

Snapshot ==
    /\ phase = "start"
    /\ phase' = "snapshot"
    /\ observed' = recordValue
    /\ expected' = revision
    /\ UNCHANGED <<kind, op, scope, revision, recordValue, local>>

Fail ==
    /\ phase \in {"start", "snapshot", "ready", "confirm404"}
    /\ phase' = "rejected"
    /\ UNCHANGED <<kind, op, scope, recordValue, revision, observed, expected, local>>

Inspect ==
    /\ phase = "snapshot"
    /\ scope = "tracked"
    /\ CASE op = "read" \/ (op = "delete" /\ observed = "absent") ->
                /\ phase' = "observed"
                /\ local' = observed
            [] OTHER ->
                /\ op \in {"update", "delete"}
                /\ observed = local
                /\ phase' = "ready"
                /\ UNCHANGED local
    /\ UNCHANGED <<kind, op, scope, recordValue, revision, observed, expected>>

Commit ==
    /\ phase = "ready"
    /\ kind = "accountSkill" => expected = revision
    /\ recordValue # "absent"
    /\ revision' = revision + 1
    /\ recordValue' = IF op = "update" THEN "desired" ELSE "absent"
    /\ phase' \in {"applied", "uncertain"}
    /\ local' = IF phase' = "applied" THEN recordValue' ELSE local
    /\ UNCHANGED <<kind, op, scope, observed, expected>>

\* A front end can return 404 even when the resource still exists.
\* Only a fresh scoped list can resolve this ambiguous delete.
Delete404 ==
    /\ phase = "ready" /\ op = "delete"
    /\ phase' = "confirm404"
    /\ UNCHANGED <<kind, op, scope, recordValue, revision, observed, expected, local>>

ConfirmGone ==
    /\ phase = "confirm404" /\ scope = "tracked" /\ recordValue = "absent"
    /\ phase' = "alreadyDeleted" /\ local' = "absent"
    /\ UNCHANGED <<kind, op, scope, recordValue, revision, observed, expected>>

Done == /\ phase \in Terminal /\ UNCHANGED vars
Next == Snapshot \/ ExternalEdit \/ Inspect \/ Commit \/ Delete404 \/ ConfirmGone \/ Fail \/ Done
Spec == Init /\ [][Next]_vars

TypeOK ==
    /\ kind \in Kinds
    /\ op \in Operations /\ scope \in {"tracked", "foreign"}
    /\ phase \in Terminal \cup {"start", "snapshot", "ready", "confirm404"}
    /\ recordValue \in Values /\ local \in Values
    /\ observed \in Values \cup {"unread"}
    /\ revision \in 0..(MaxRevision + 1) /\ expected \in 0..MaxRevision

VerifiedObservation ==
    /\ phase = "observed" => (scope = "tracked" /\ local = observed)
    /\ phase = "alreadyDeleted" => (scope = "tracked" /\ local = "absent" /\ recordValue = "absent")

PreserveOnError == phase \in {"rejected", "uncertain"} => local = "original"

\* Check the actual pre-commit state. Comparing just the post-write value
\* would miss a stale write that overwrote an intervening change.
WriteGuard ==
    (phase = "ready" /\ phase' \in {"applied", "uncertain"}) =>
        /\ scope = "tracked"
        /\ observed = "original"
        /\ kind = "accountSkill" => (recordValue = "original" /\ revision = expected)
SafeWrites == [][WriteGuard]_vars
=============================================================================
