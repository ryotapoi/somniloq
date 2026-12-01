------------------------- MODULE ImportConcurrency -------------------------
EXTENDS Naturals

CONSTANTS Source, Locked, CheckCursors, Mutation

VARIABLES fs, runs, clock, db, published, writer, events, audit, siblingFirst
vars == <<fs, runs, clock, db, published, writer, events, audit, siblingFirst>>

Pair == {"A", "B"}
Probe == "retry"
Actors == Pair \cup {Probe}
Base == "base"
Sibling == "sibling"
Paths == {Base, Sibling}
None == "none"
Codex == Source = "Codex"
Empty == [p \in Paths |-> 0]
Absent == [version |-> 0, at |-> 0]
EmptyCursors == [p \in Paths |-> Absent]
InitialBody == [Empty EXCEPT ![Base] = 1]
InitialCursors == [EmptyCursors EXCEPT ![Base] = [version |-> 1, at |-> 1]]
InitialRun == [phase |-> "new", mode |-> None, at |-> 0, paths |-> {},
               todo |-> {}, expected |-> EmptyCursors, seen |-> Empty,
               missing |-> FALSE, replace |-> FALSE, skipped |-> FALSE,
               reading |-> FALSE]
InitialDB == [body |-> Empty, cursors |-> EmptyCursors, at |-> 0]
End(i) == runs[i].phase \in {"done", "failed", "busy"}
Active(i) == runs[i].phase # "new" /\ ~End(i)
Full(i) == runs[i].mode = "full"
FinishedRun(i, phase) == [InitialRun EXCEPT !.phase = phase, !.mode = runs[i].mode]
Readers == {i \in Actors : runs[i].reading}
Earlier(todo) ==
    IF Sibling \in todo /\ (siblingFirst \/ Base \notin todo) THEN Sibling ELSE Base
Versions(cursors) == [p \in Paths |-> cursors[p].version]
Max(a,b) == IF a >= b THEN a ELSE b
PathsWithBody(body) == {p \in Paths : body[p] > 0}
CurrentInput == PathsWithBody(fs)
Modes == {"delta", "full"}
Mixed == {runs[i].mode : i \in Pair} = Modes
With(tag, flag) == IF flag THEN {tag} ELSE {}

Init ==
    /\ fs = InitialBody
    /\ runs = [i \in Actors |-> InitialRun]
    /\ clock = 1
    /\ \E seeded \in BOOLEAN:
        /\ db = IF seeded
                THEN [body |-> InitialBody, cursors |-> InitialCursors, at |-> 1]
                ELSE InitialDB
        /\ published = db.body
    /\ writer = None
    /\ events = {}
    /\ audit = None
    /\ siblingFirst \in BOOLEAN

\* JSONL producer: one append to a listed file, one new file for the same owner.
Grow(p) ==
    /\ ~End(Probe)
    /\ fs[p] = IF p = Base THEN 1 ELSE 0
    /\ fs' = [fs EXCEPT ![p] = @ + 1]
    /\ UNCHANGED <<runs, clock, db, published, writer, events, audit, siblingFirst>>

\* cmd/somniloq/import.go importConfiguredCmd; operation_lock.go LockOperation;
\* import.go Import/timeNow samples a whole second after acquiring the lock.
Start(i) ==
    /\ runs[i].phase = "new"
    /\ i # Probe \/ (\A j \in Pair: End(j))
    /\ \E mode \in (IF i = Probe THEN {"delta"} ELSE Modes):
        IF Locked /\ (\E j \in Actors: Active(j))
        THEN /\ runs' = [runs EXCEPT ![i].phase = "busy", ![i].mode = mode]
             /\ events' = {"Busy"}
             /\ UNCHANGED clock
        ELSE /\ \E at \in (IF i = Probe THEN {clock} ELSE {clock, clock + 1}):
                    /\ runs' = [runs EXCEPT ![i] =
                        [@ EXCEPT !.phase = "scan", !.mode = mode, !.at = at]]
                    /\ clock' = at
             /\ events' = With("Overlap", \E j \in Pair: Active(j))
                 \cup With("MixedOverlap", \E j \in Pair: Active(j) /\ runs[j].mode # mode)
    /\ UNCHANGED <<fs, db, published, writer, audit, siblingFirst>>

\* import_codex.go importCodexGroups; import_claude.go importClaudeSnapshots:
\* ScanFiles observes the optional path once; both adapters fix that path list.
Scan(i) ==
    /\ runs[i].phase = "scan"
    /\ runs' = [runs EXCEPT ![i] =
        [@ EXCEPT !.paths = CurrentInput, !.todo = CurrentInput,
         !.phase = IF Full(i) THEN IF Codex THEN "index" ELSE "read" ELSE "capture"]]
    /\ UNCHANGED <<fs, clock, db, published, writer, events, audit, siblingFirst>>

\* GetImportState, once per listed path: delta before file reads, Claude full after.
Capture(i) ==
    /\ runs[i].phase = "capture"
    /\ LET p == Earlier(runs[i].todo)
           rest == runs[i].todo \ {p}
       IN runs' = [runs EXCEPT ![i] =
           [@ EXCEPT !.expected[p] = db.cursors[p],
            !.phase = IF rest # {} THEN "capture"
                      ELSE IF Full(i) THEN "ready"
                      ELSE IF Codex THEN "index" ELSE "read",
            !.todo = IF rest = {} /\ ~Full(i) THEN runs[i].paths ELSE rest]]
    /\ UNCHANGED <<fs, clock, db, published, writer, events, audit, siblingFirst>>

\* codex.Adapter.BuildImportIndex reads each file for its stable owner ID.
Index(i) ==
    /\ runs[i].phase = "index"
    /\ LET rest == runs[i].todo \ {Earlier(runs[i].todo)}
       IN runs' = [runs EXCEPT ![i] =
           [@ EXCEPT !.todo = rest,
            !.phase = IF rest # {} THEN "index" ELSE IF Full(i) THEN "ready" ELSE "missing"]]
    /\ UNCHANGED <<fs, clock, db, published, writer, events, audit, siblingFirst>>

\* Codex delta: codexImportHasMissingSavedPath queries saved paths before hashing.
FindMissing(i) ==
    /\ runs[i].phase = "missing"
    /\ LET missing == \E p \in Paths \ runs[i].paths: db.cursors[p] # Absent
           hashable == ~missing /\ \A p \in runs[i].paths: runs[i].expected[p] # Absent
       IN runs' = [runs EXCEPT ![i] =
           [@ EXCEPT !.missing = missing, !.todo = runs[i].paths,
            !.phase = IF hashable THEN "hash" ELSE "read"]]
    /\ UNCHANGED <<fs, clock, db, published, writer, events, audit, siblingFirst>>

\* Codex delta's HashFile fast path, including short-circuit on first mismatch.
Hash(i) ==
    /\ runs[i].phase = "hash"
    /\ LET r == runs[i]
           p == Earlier(r.todo)
           rest == r.todo \ {p}
           equal == fs[p] = r.expected[p].version \/ Mutation = "skip"
       IN runs' = [runs EXCEPT ![i] =
           [@ EXCEPT !.seen[p] = fs[p],
            !.todo = IF equal THEN rest ELSE r.paths,
            !.phase = IF ~equal THEN "read" ELSE IF rest = {} THEN "skip" ELSE "hash"]]
    /\ UNCHANGED <<fs, clock, db, published, writer, events, audit, siblingFirst>>

\* BuildGroups / BuildSnapshots: each path supplies bytes independently.
\* Codex full reads after taking the write reservation (first DELETE).
Read(i) ==
    /\ runs[i].phase = "read"
    /\ LET p == Earlier(runs[i].todo)
           rest == runs[i].todo \ {p}
       IN runs' = [runs EXCEPT ![i] =
           [@ EXCEPT !.seen[p] = fs[p],
            !.todo = IF rest = {} /\ Full(i) /\ ~Codex THEN runs[i].paths ELSE rest,
            !.phase = IF rest # {} THEN "read"
                      ELSE IF ~Full(i) THEN "compare"
                      ELSE IF Codex THEN "staged" ELSE "capture"]]
    /\ UNCHANGED <<fs, clock, db, published, writer, events, audit, siblingFirst>>

\* Codex compares hashes again after loading; Claude compares file hashes and
\* calls claudeOwnerUnchanged before Begin. With fixed metadata, only its
\* message query can change the decision. No skip is reported for owner-only equality.
Compare(i) ==
    /\ runs[i].phase = "compare"
    /\ LET r == runs[i]
           skip == r.seen = Versions(r.expected) \/
                   (Mutation = "skip" /\ r.expected[Base] # Absent)
       IN runs' = [runs EXCEPT ![i] =
           [@ EXCEPT !.skipped = skip,
            !.replace = ~skip /\ (Codex \/ r.seen # db.body),
            !.phase = IF skip /\ Codex THEN "skip" ELSE "ready"]]
    /\ UNCHANGED <<fs, clock, db, published, writer, events, audit, siblingFirst>>

\* DB.Begin is deferred; it does not yet take a SQLite read or write lock.
Begin(i) ==
    /\ runs[i].phase = "ready"
    /\ runs' = [runs EXCEPT ![i] =
        [@ EXCEPT !.phase = IF Codex /\ Full(i) THEN "write" ELSE "validate",
         !.todo = runs[i].paths]]
    /\ UNCHANGED <<fs, clock, db, published, writer, events, audit, siblingFirst>>

\* getImportState in the transaction, on a repeatable SQLite snapshot.
\* With rollback journaling, Commit cannot pass a different transaction's reader.
Validate(i) ==
    /\ runs[i].phase = "validate"
    /\ LET r == runs[i]
           p == Earlier(r.todo)
           rest == r.todo \ {p}
           conflict == CheckCursors /\ r.expected[p] # db.cursors[p]
           next == IF rest # {} THEN "validate" ELSE "write"
       IN /\ runs' = [runs EXCEPT ![i] =
           IF conflict THEN FinishedRun(i, "failed")
           ELSE [@ EXCEPT !.reading = TRUE, !.todo = rest, !.phase = next]]
          /\ events' = With("CursorRejected", conflict)
    /\ UNCHANGED <<fs, clock, db, published, writer, audit, siblingFirst>>

\* First DELETE, UPSERT or Claude parent UPDATE reserves the only SQLite writer. If already
\* reserved, the statement can fail with SQLITE_BUSY or wait until enabled.
Write(i) ==
    /\ runs[i].phase = "write"
    /\ writer = None
    /\ writer' = i
    /\ runs' = [runs EXCEPT ![i] =
        [@ EXCEPT !.phase = IF Codex /\ Full(i) THEN "read" ELSE "staged"]]
    /\ UNCHANGED <<fs, clock, db, published, events, audit, siblingFirst>>

\* SQL/read failure rolls back, including a failed SQLite transaction upgrade
\* or commit. Writes before Commit are local and never change db.
Rollback(i) ==
    /\ runs[i].phase \in {"validate", "write", "staged"}
       \/ (writer = i /\ runs[i].phase = "read")
    /\ runs' = [runs EXCEPT ![i] = FinishedRun(i, "failed")]
    /\ writer' = IF writer = i THEN None ELSE writer
    /\ events' = {"Rollback"}
    /\ UNCHANGED <<fs, clock, db, published, audit, siblingFirst>>

\* The local SQL statements are summarized by their committed effect.
\* Codex delta retains unlisted origins only if the earlier query found one.
\* Claude delta rewrites an owner but advances only the changed file cursors.
BodyAfter(i) ==
    LET r == runs[i] IN
    IF Mutation = "body" THEN Empty
    ELSE IF Full(i) THEN r.seen
    ELSE IF ~r.replace THEN db.body
    ELSE [p \in Paths |->
        IF Codex /\ r.missing /\ p \notin r.paths THEN db.body[p] ELSE r.seen[p]]

CursorsAfter(i) ==
    LET r == runs[i] IN
    [p \in Paths |->
        IF Mutation = "cursor" /\ p = Base THEN Absent
        ELSE IF p \in r.paths /\ ~r.skipped /\ (Full(i) \/ Codex \/ r.seen[p] # r.expected[p].version)
        THEN [version |-> r.seen[p], at |-> IF Mutation = "cursor-time" THEN 0 ELSE r.at]
        ELSE IF Full(i) THEN Absent ELSE db.cursors[p]]

TimeAfter(i) ==
    IF Mutation = "session-time" THEN 0
    ELSE IF Full(i) \/ runs[i].replace THEN runs[i].at ELSE db.at

\* writeTx.Commit in db.go, after persistCodexGroup / PersistMessage and
\* UpsertImportState. Deletions and writes become visible together.
Commit(i) ==
    /\ runs[i].phase = "staged"
    /\ writer = i
    /\ Readers \ {i} = {}
    /\ LET r == runs[i]
           body == BodyAfter(i)
           cursors == CursorsAfter(i)
           at == TimeAfter(i)
           listed == r.paths
           loses == {p \in Paths : body[p] < db.body[p]}
           regresses == {p \in Paths : cursors[p].version < db.cursors[p].version}
       IN /\ db' = [body |-> body, cursors |-> cursors, at |-> at]
          /\ published' = [p \in Paths |-> Max(published[p], body[p])]
          /\ events' = With(IF Full(i) THEN "FullCommitted" ELSE "DeltaCommitted", ~r.skipped)
               \cup With("Retained", Codex /\ r.missing /\ r.replace /\
                            (\E p \in Paths \ listed: db.body[p] > 0))
               \cup With(IF Full(i) THEN "BodyPathFull" ELSE "BodyPathDelta", loses \ listed # {})
               \cup With(IF Full(i) THEN "BodyVersionFull" ELSE "BodyVersionDelta", loses \cap listed # {})
               \cup With(IF Full(i) THEN "CursorPathFull" ELSE "CursorPathDelta", regresses \ listed # {})
               \cup With(IF Full(i) THEN "CursorVersionFull" ELSE "CursorVersionDelta", regresses \cap listed # {})
               \cup With(IF Full(i) THEN "SessionTimeFull" ELSE "SessionTimeDelta", at < db.at)
               \cup With(IF Full(i) THEN "CursorTimeFull" ELSE "CursorTimeDelta",
                         \E p \in Paths: cursors[p] # Absent /\ cursors[p].at < db.cursors[p].at)
    /\ runs' = [runs EXCEPT ![i].phase = IF runs[i].skipped THEN "skip" ELSE "committed", ![i].reading = FALSE]
    /\ writer' = None
    /\ UNCHANGED <<fs, clock, audit, siblingFirst>>

\* The CLI still holds LockOperation while it reports a successful commit.
ReportCommit(i) ==
    /\ runs[i].phase = "committed"
    /\ runs' = [runs EXCEPT ![i] = FinishedRun(i, "done")]
    /\ UNCHANGED <<fs, clock, db, published, writer, events, audit, siblingFirst>>

\* Codex returns after its skip branch; Claude first commits its parent UPDATE.
\* The report is a separate observation of committed body.
ReportSkip(i) ==
    /\ runs[i].phase = "skip"
    /\ runs' = [runs EXCEPT ![i] = FinishedRun(i, "done")]
    /\ events' = {"Skipped"} \cup
       With(IF i # Probe THEN "SkipPair"
            ELSE IF \E j \in Pair: runs[j].phase # "done" THEN "SkipRetryAfterFailure"
            ELSE IF Mixed THEN "SkipRetryMixed" ELSE "SkipRetrySame",
            \E p \in Paths: db.body[p] < Max(published[p], runs[i].seen[p]))
    /\ UNCHANGED <<fs, clock, db, published, writer, audit, siblingFirst>>

\* A canonical terminal state per finding gives TLC one shortest trace per
\* label with -continue. The ordinary successors remain available.
Emit(tag) ==
    /\ tag \in events
    /\ audit' = tag
    /\ siblingFirst' = FALSE
    /\ fs' = Empty
    /\ runs' = [i \in Actors |-> InitialRun]
    /\ clock' = 0
    /\ db' = InitialDB
    /\ published' = Empty
    /\ writer' = None
    /\ events' = {}

Next ==
    /\ audit = None
    /\ \/ \E p \in Paths: Grow(p)
       \/ \E i \in Actors: Start(i) \/ Scan(i) \/ Capture(i) \/ Index(i)
             \/ FindMissing(i) \/ Hash(i) \/ Read(i) \/ Compare(i) \/ Begin(i)
             \/ Validate(i) \/ Write(i) \/ Rollback(i) \/ Commit(i)
             \/ ReportSkip(i) \/ ReportCommit(i)
       \/ \E tag \in events: Emit(tag)

BodyPreserved == audit \notin {"BodyPathFull", "BodyVersionFull", "BodyPathDelta", "BodyVersionDelta"}
CursorPreserved == audit \notin {"CursorPathFull", "CursorVersionFull", "CursorPathDelta", "CursorVersionDelta"}
TimePreserved == audit \notin {"SessionTimeFull", "SessionTimeDelta", "CursorTimeFull", "CursorTimeDelta"}
SkipHasBody == audit \notin {"SkipPair", "SkipRetryMixed", "SkipRetrySame", "SkipRetryAfterFailure"}
Coverage == audit \notin {"Busy", "Overlap", "MixedOverlap", "Rollback", "CursorRejected", "FullCommitted",
                          "DeltaCommitted", "Retained", "Skipped"}
=============================================================================
