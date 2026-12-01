---------------------------- MODULE Migration ----------------------------
CONSTANT Mutation
VARIABLES phase, receipt, pending, failed, imported, replaced,
          legacyOwners, legacyBody, currentOwners, currentBody, path

Groups == {"with-body", "empty"}
WithBody == "with-body"
Empty == "empty"

SnapshotBody(owner) ==
    IF owner = WithBody THEN {"shared history", "legacy-only history"}
    ELSE {"old empty-owner history"}

ImportedBody(owner) ==
    IF owner = WithBody THEN {"shared history"} ELSE {"prior current history"}

ParsedBody(owner) == IF owner = WithBody THEN {"shared history"} ELSE {}

Init ==
    /\ phase = "idle"
    /\ receipt = FALSE
    /\ pending = {}
    /\ failed = {}
    /\ imported = {}
    /\ replaced = {}
    /\ legacyOwners = {}
    /\ legacyBody = [owner \in Groups |-> {}]
    /\ currentOwners = {}
    /\ currentBody = [owner \in Groups |-> {}]
    /\ path = "start"

StartMigration ==
    /\ phase = "idle"
    /\ phase' = IF receipt /\ Mutation # "repeat-copy" THEN "groups" ELSE "copy"
    /\ pending' = Groups
    /\ failed' = {}
    /\ path' = IF path = "imported" THEN "retrying" ELSE path
    /\ UNCHANGED <<receipt, imported, replaced, legacyOwners, legacyBody, currentOwners, currentBody>>

CommitCopy ==
    /\ phase = "copy"
    /\ phase' = "groups"
    /\ receipt' = TRUE
    /\ legacyOwners' = Groups
    /\ legacyBody' = [owner \in Groups |-> SnapshotBody(owner)]
    /\ UNCHANGED <<pending, failed, imported, replaced, currentOwners, currentBody, path>>

StopMigration ==
    /\ phase # "idle"
    /\ phase' = "idle"
    /\ pending' = {}
    /\ failed' = {}
    /\ path' = IF path = "failed" THEN "released"
               ELSE IF path = "retrying" THEN "imported"
               ELSE IF phase = "copy" /\ path = "start" THEN "stopped-before-copy"
               ELSE path
    /\ legacyOwners' = IF phase = "copy" /\ Mutation = "expose-uncommitted-copy"
                        THEN Groups ELSE legacyOwners
    /\ legacyBody' = IF phase = "copy" /\ Mutation = "expose-uncommitted-copy"
                      THEN [owner \in Groups |-> SnapshotBody(owner)] ELSE legacyBody
    /\ UNCHANGED <<receipt, imported, replaced, currentOwners, currentBody>>

FailGroup(owner) ==
    /\ phase = "groups"
    /\ owner \in pending
    /\ pending' = pending \ {owner}
    /\ failed' = failed \cup {owner}
    /\ path' = IF owner = WithBody /\ owner \notin replaced /\ currentBody[owner] = {}
                 /\ path \in {"start", "stopped-before-copy"} THEN "failed" ELSE path
    /\ legacyBody' = IF Mutation = "lose-old-body" THEN [legacyBody EXCEPT ![owner] = {}]
                      ELSE legacyBody
    /\ legacyOwners' = IF Mutation = "lose-old-owner" THEN legacyOwners \ {owner}
                        ELSE legacyOwners
    /\ currentBody' =
        IF \/ /\ Mutation = "lose-current-body-on-failure"
              /\ owner \in replaced
           \/ /\ Mutation = "lose-imported-body-on-retry"
              /\ owner = WithBody
              /\ path = "retrying"
              /\ owner \in imported \ replaced
        THEN [currentBody EXCEPT ![owner] = {}]
        ELSE currentBody
    /\ UNCHANGED <<phase, receipt, imported, replaced, currentOwners>>

CommitGroup(owner) ==
    /\ phase = "groups"
    /\ owner \in pending
    /\ pending' = pending \ {owner}
    /\ replaced' = replaced \cup {owner}
    /\ legacyOwners' = CASE Mutation = "remove-other-owner" -> {}
                         [] Mutation = "keep-replaced-owner" -> legacyOwners
                         [] OTHER -> legacyOwners \ {owner}
    /\ legacyBody' = CASE Mutation = "remove-other-body" -> [g \in Groups |-> {}]
                       [] Mutation = "keep-replaced-body" -> legacyBody
                       [] OTHER -> [legacyBody EXCEPT ![owner] = {}]
    /\ currentOwners' = IF Mutation = "omit-current-owner" THEN currentOwners
                         ELSE currentOwners \cup {owner}
    /\ currentBody' = [currentBody EXCEPT ![owner] =
                         CASE owner = Empty /\ Mutation = "make-empty-nonempty" -> SnapshotBody(owner)
                           [] owner = Empty /\ Mutation = "keep-current-body-on-empty" -> currentBody[owner]
                           [] owner = WithBody /\ Mutation = "omit-replacement-body" -> {}
                           [] OTHER -> ParsedBody(owner)]
    /\ path' = IF owner = WithBody /\ path = "retrying" THEN "replaced"
               ELSE IF owner = WithBody /\ path \in {"failed", "released"} THEN "start"
               ELSE path
    /\ UNCHANGED <<phase, receipt, failed, imported>>

CommitImport(owner) ==
    /\ phase = "idle"
    /\ receipt
    /\ owner = Empty => owner \notin replaced
    /\ imported' = imported \cup {owner}
    /\ currentOwners' = currentOwners \cup {owner}
    /\ currentBody' = [currentBody EXCEPT ![owner] = ImportedBody(owner)]
    /\ path' = IF owner = WithBody /\ path = "released" THEN "imported" ELSE path
    /\ UNCHANGED <<phase, receipt, pending, failed, replaced, legacyOwners, legacyBody>>

Next ==
    \/ StartMigration
    \/ CommitCopy
    \/ StopMigration
    \/ \E owner \in Groups : FailGroup(owner) \/ CommitGroup(owner) \/ CommitImport(owner)

CopyBoundary ==
    IF receipt THEN phase # "copy"
    ELSE /\ legacyOwners = {}
         /\ \A owner \in Groups : legacyBody[owner] = {}

RetainedOwners == receipt => Groups \ replaced \subseteq legacyOwners

RetainedBody ==
    receipt => \A owner \in Groups \ replaced : legacyBody[owner] = SnapshotBody(owner)

RetiredOwners == replaced \cap legacyOwners = {}

RetiredBody == \A owner \in replaced : legacyBody[owner] = {}

ReplacementOwner == replaced \subseteq currentOwners

NonemptyReplacement == WithBody \in replaced => currentBody[WithBody] = ParsedBody(WithBody)

ImportedBodyPreserved ==
    \A owner \in imported \ replaced : currentBody[owner] = ImportedBody(owner)

EmptyReplacement == Empty \in replaced => currentBody[Empty] = {}

VisibleOld(owner) == IF owner \in legacyOwners THEN legacyBody[owner] ELSE {}

VisibleCurrent(owner) ==
    IF Mutation = "show-old-through-current-ref" /\ owner = Empty THEN VisibleOld(owner)
    ELSE IF owner \in currentOwners THEN currentBody[owner] ELSE {}

ShowsBoth(owner) == VisibleOld(owner) # {} /\ VisibleCurrent(owner) # {}

NoDoubleDisplay == \A owner \in Groups : ~ShowsBoth(owner)

KnownImportOverlap(owner) ==
    /\ receipt
    /\ owner \in imported \ replaced
    /\ VisibleOld(owner) = SnapshotBody(owner)
    /\ VisibleCurrent(owner) = ImportedBody(owner)

NoUnexpectedDoubleDisplay ==
    \A owner \in Groups : ShowsBoth(owner) => KnownImportOverlap(owner)

StoppedBeforeCopy == phase = "idle" /\ ~receipt /\ path = "stopped-before-copy"
Copied == phase = "groups" /\ receipt /\ pending = Groups /\ replaced = {}
PartialFailure ==
    /\ phase = "groups"
    /\ failed = {WithBody}
    /\ pending = {}
    /\ replaced = {Empty}
    /\ path = "failed"
ImportedAfterFailure == phase = "idle" /\ path = "imported" /\ ShowsBoth(WithBody)
RetryWithOverlap == phase = "groups" /\ path = "retrying" /\ ShowsBoth(WithBody)
RetryFailedWithOverlap ==
    phase = "groups" /\ path = "retrying" /\ WithBody \in failed /\ ShowsBoth(WithBody)
ReplacedAfterRetry ==
    /\ phase = "idle"
    /\ path = "replaced"
    /\ WithBody \in replaced
    /\ ~ShowsBoth(WithBody)
FailedAfterSuccess == phase = "groups" /\ WithBody \in (failed \cap replaced)
EmptyCommit ==
    /\ Empty \in replaced
    /\ Empty \in currentOwners
    /\ currentBody[Empty] = {}

EmptyCommitAfterImport == EmptyCommit /\ Empty \in imported

NeverStoppedBeforeCopy == ~StoppedBeforeCopy
NeverCopied == ~Copied
NeverPartialFailure == ~PartialFailure
NeverImportedAfterFailure == ~ImportedAfterFailure
NeverRetryWithOverlap == ~RetryWithOverlap
NeverRetryFailedWithOverlap == ~RetryFailedWithOverlap
NeverReplacedAfterRetry == ~ReplacedAfterRetry
NeverFailedAfterSuccess == ~FailedAfterSuccess
NeverEmptyCommit == ~EmptyCommit
NeverEmptyCommitAfterImport == ~EmptyCommitAfterImport

=============================================================================
