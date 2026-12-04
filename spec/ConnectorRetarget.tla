------------------------- MODULE ConnectorRetarget -------------------------
EXTENDS Naturals

\* A PATCH that changes the URL, transport, command, or arguments. The API
\* preserves omitted credentials and has no conditional revision parameter.
VARIABLES phase, remoteDestination, remoteKey, sawKey, changeCount,
          wantsNewKey, clearOnWire
vars == <<phase, remoteDestination, remoteKey, sawKey, changeCount,
          wantsNewKey, clearOnWire>>

Init ==
    /\ phase = "plan"
    /\ remoteDestination = "original"
    /\ remoteKey \in {"absent", "original-key"}
    /\ wantsNewKey \in BOOLEAN
    /\ sawKey = "unread"
    /\ changeCount = 0
    /\ clearOnWire = FALSE

Read ==
    /\ phase = "plan"
    /\ sawKey' = remoteKey
    /\ phase' = "read"
    /\ UNCHANGED <<remoteDestination, remoteKey, wantsNewKey, changeCount, clearOnWire>>

Prepare ==
    /\ phase = "read"
    /\ IF sawKey = "absent" /\ ~wantsNewKey
          THEN /\ phase' = "ready" /\ clearOnWire' = TRUE
          ELSE /\ phase' = "rejected" /\ clearOnWire' = FALSE
    /\ UNCHANGED <<remoteDestination, remoteKey, wantsNewKey, changeCount, sawKey>>

\* A second operator may clear or attach a key after the provider's GET.
ExternalWrite ==
    /\ phase \in {"read", "ready"} /\ changeCount < 2
    /\ remoteKey' \in {"absent", "original-key", "rotated-key"}
    /\ changeCount' = changeCount + 1
    /\ UNCHANGED <<phase, remoteDestination, wantsNewKey, sawKey, clearOnWire>>

Apply ==
    /\ phase = "ready"
    /\ phase' = "committed"
    /\ remoteDestination' = "replacement"
    /\ remoteKey' = IF clearOnWire THEN "absent" ELSE remoteKey
    /\ UNCHANGED <<wantsNewKey, changeCount, sawKey, clearOnWire>>

Done == /\ phase \in {"committed", "rejected"} /\ UNCHANGED vars
Next == Read \/ Prepare \/ ExternalWrite \/ Apply \/ Done
Spec == Init /\ [][Next]_vars

SeparateRemoval ==
    remoteDestination = "replacement" => (sawKey = "absent" /\ ~wantsNewKey)
NoForwardedKey ==
    remoteDestination = "replacement" => remoteKey = "absent"
=============================================================================
