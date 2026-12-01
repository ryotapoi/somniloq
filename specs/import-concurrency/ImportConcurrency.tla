------------------------- MODULE ImportConcurrency -------------------------
EXTENDS Naturals

CONSTANTS Source, Mutation

VARIABLES fs, runs, clock, db, published, events, audit, siblingFirst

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
               todo |-> {}, previous |-> EmptyCursors, seen |-> Empty,
               missing |-> FALSE, replace |-> FALSE, skipped |-> FALSE]
InitialDB == [body |-> Empty, cursors |-> EmptyCursors, at |-> 0]
End(i) == runs[i].phase \in {"done", "failed", "busy"}
Active(i) == runs[i].phase # "new" /\ ~End(i)
Full(i) == runs[i].mode = "full"
FinishedRun(i, phase) == [InitialRun EXCEPT !.phase = phase, !.mode = runs[i].mode]
Earlier(todo) ==
    IF Sibling \in todo /\ (siblingFirst \/ Base \notin todo) THEN Sibling ELSE Base
Versions(cursors) == [p \in Paths |-> cursors[p].version]
Max(a,b) == IF a >= b THEN a ELSE b
PathsWithBody(body) == {p \in Paths : body[p] > 0}
CurrentInput == PathsWithBody(fs)
Modes == {"delta", "full"}
Reporting(i) == runs[i].phase \in {"committed", "skip", "rolled-back"}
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
    /\ events = {}
    /\ audit = None
    /\ siblingFirst \in BOOLEAN

\* JSONL producer: one append to a listed file, one new file for the same owner.
Grow(p) ==
    /\ ~End(Probe)
    /\ fs[p] = IF p = Base THEN 1 ELSE 0
    /\ fs' = [fs EXCEPT ![p] = @ + 1]
    /\ events' = With("GrowthAfterRead", \E i \in Actors: Active(i) /\ runs[i].seen[p] > 0)
         \cup With("FileAddedAfterScan", p = Sibling /\ \E i \in Actors:
                    Active(i) /\ runs[i].phase # "scan" /\ p \notin runs[i].paths)
    /\ UNCHANGED <<runs, clock, db, published, audit, siblingFirst>>

\* cmd/somniloq/import.go importConfiguredCmd; operation_lock.go LockOperation;
\* import.go Import/timeNow samples a whole second after acquiring the lock.
Start(i) ==
    /\ runs[i].phase = "new"
    /\ i # Probe \/ (\A j \in Pair: End(j))
    /\ \E mode \in (IF i = Probe THEN {"delta"} ELSE Modes):
        IF \E j \in Actors: Active(j)
        THEN /\ runs' = [runs EXCEPT ![i].phase = "busy", ![i].mode = mode]
             /\ events' = {"Busy"}
                 \cup With("MixedModeBusy", \E j \in Pair: Active(j) /\ runs[j].mode # mode)
                 \cup With("BusyWhileReporting", \E j \in Actors: Reporting(j))
             /\ UNCHANGED clock
        ELSE /\ \E at \in (IF i = Probe THEN {clock} ELSE {clock, clock + 1}):
                    /\ runs' = [runs EXCEPT ![i] =
                        [@ EXCEPT !.phase = "scan", !.mode = mode, !.at = at]]
                    /\ clock' = at
             /\ events' = {}
    /\ UNCHANGED <<fs, db, published, audit, siblingFirst>>

\* import_codex.go importCodexGroups; import_claude.go importClaudeSnapshots:
\* ScanFiles observes the optional path once; both adapters fix that path list.
Scan(i) ==
    /\ runs[i].phase = "scan"
    /\ runs' = [runs EXCEPT ![i] =
        [@ EXCEPT !.paths = CurrentInput, !.todo = CurrentInput,
         !.phase = IF ~Full(i) THEN "capture" ELSE IF Codex THEN "index" ELSE "read"]]
    /\ UNCHANGED <<fs, clock, db, published, events, audit, siblingFirst>>

\* GetImportState supplies prior hashes for delta change detection.
Capture(i) ==
    /\ runs[i].phase = "capture"
    /\ LET p == Earlier(runs[i].todo)
           rest == runs[i].todo \ {p}
       IN runs' = [runs EXCEPT ![i] =
           [@ EXCEPT !.previous[p] = db.cursors[p],
            !.phase = IF rest # {} THEN "capture" ELSE IF Codex THEN "index" ELSE "read",
            !.todo = IF rest # {} THEN rest ELSE runs[i].paths]]
    /\ UNCHANGED <<fs, clock, db, published, events, audit, siblingFirst>>

\* codex.Adapter.BuildImportIndex reads each file for its stable owner ID.
Index(i) ==
    /\ runs[i].phase = "index"
    /\ LET rest == runs[i].todo \ {Earlier(runs[i].todo)}
       IN runs' = [runs EXCEPT ![i] =
           [@ EXCEPT !.todo = rest,
            !.phase = IF rest # {} THEN "index" ELSE IF Full(i) THEN "ready" ELSE "missing"]]
    /\ UNCHANGED <<fs, clock, db, published, events, audit, siblingFirst>>

\* Codex delta: codexImportHasMissingSavedPath queries saved paths before hashing.
FindMissing(i) ==
    /\ runs[i].phase = "missing"
    /\ LET missing == \E p \in Paths \ runs[i].paths: db.cursors[p] # Absent
           hashable == ~missing /\ \A p \in runs[i].paths: runs[i].previous[p] # Absent
       IN runs' = [runs EXCEPT ![i] =
           [@ EXCEPT !.missing = missing, !.todo = runs[i].paths,
            !.phase = IF hashable THEN "hash" ELSE "read"]]
    /\ UNCHANGED <<fs, clock, db, published, events, audit, siblingFirst>>

\* Codex delta's HashFile fast path, including short-circuit on first mismatch.
Hash(i) ==
    /\ runs[i].phase = "hash"
    /\ LET r == runs[i]
           p == Earlier(r.todo)
           rest == r.todo \ {p}
           equal == fs[p] = r.previous[p].version \/ Mutation = "skip"
       IN runs' = [runs EXCEPT ![i] =
           [@ EXCEPT !.seen[p] = fs[p],
            !.todo = IF equal THEN rest ELSE r.paths,
            !.phase = IF ~equal THEN "read" ELSE IF rest = {} THEN "skip" ELSE "hash"]]
    /\ UNCHANGED <<fs, clock, db, published, events, audit, siblingFirst>>

\* BuildGroups / BuildSnapshots: each path supplies bytes independently.
\* Codex full reads after taking the write reservation (first DELETE).
Read(i) ==
    /\ runs[i].phase = "read"
    /\ LET p == Earlier(runs[i].todo)
           rest == runs[i].todo \ {p}
       IN runs' = [runs EXCEPT ![i] =
           [@ EXCEPT !.seen[p] = fs[p],
            !.todo = rest,
            !.phase = IF rest # {} THEN "read"
                      ELSE IF ~Full(i) THEN "compare"
                      ELSE IF Codex THEN "staged" ELSE "ready"]]
    /\ UNCHANGED <<fs, clock, db, published, events, audit, siblingFirst>>

\* Codex compares hashes again after loading; Claude compares file hashes and
\* calls claudeOwnerUnchanged before Begin. With fixed metadata, only its
\* message query can change the decision. No skip is reported for owner-only equality.
Compare(i) ==
    /\ runs[i].phase = "compare"
    /\ LET r == runs[i]
           skip == r.seen = Versions(r.previous) \/
                   (Mutation = "skip" /\ r.previous[Base] # Absent)
       IN runs' = [runs EXCEPT ![i] =
           [@ EXCEPT !.skipped = skip,
            !.replace = ~skip /\ (Codex \/ r.seen # db.body),
            !.phase = IF skip /\ Codex THEN "skip" ELSE "ready"]]
    /\ UNCHANGED <<fs, clock, db, published, events, audit, siblingFirst>>

\* Codex full deletes the input within the transaction before reading bodies.
Begin(i) ==
    /\ runs[i].phase = "ready"
    /\ runs' = [runs EXCEPT ![i].phase = "write",
                         ![i].todo = IF Codex /\ Full(i) THEN runs[i].paths ELSE {}]
    /\ UNCHANGED <<fs, clock, db, published, events, audit, siblingFirst>>

Write(i) ==
    /\ runs[i].phase = "write"
    /\ runs' = [runs EXCEPT ![i] =
        [@ EXCEPT !.phase = IF Codex /\ Full(i) THEN "read" ELSE "staged"]]
    /\ UNCHANGED <<fs, clock, db, published, events, audit, siblingFirst>>

Rollback(i) ==
    /\ runs[i].phase \in {"write", "staged"}
       \/ (Codex /\ Full(i) /\ runs[i].phase = "read")
    /\ runs' = [runs EXCEPT ![i].phase = "rolled-back"]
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
        ELSE IF p \in r.paths /\ ~r.skipped /\ (Full(i) \/ Codex \/ r.seen[p] # r.previous[p].version)
        THEN [version |-> r.seen[p],
              at |-> IF Mutation = "cursor-time" /\ r.seen[p] > db.body[p] THEN 0 ELSE r.at]
        ELSE IF Full(i) THEN Absent ELSE db.cursors[p]]

TimeAfter(i) ==
    IF Mutation = "session-time" /\ (\E p \in Paths: runs[i].seen[p] > db.body[p]) THEN 0
    ELSE IF Full(i) \/ runs[i].replace THEN runs[i].at ELSE db.at

\* writeTx.Commit in db.go, after persistCodexGroup / PersistMessage and
\* UpsertImportState. Deletions and writes become visible together.
Commit(i) ==
    /\ runs[i].phase = "staged"
    /\ LET r == runs[i]
           body == BodyAfter(i)
           cursors == CursorsAfter(i)
           at == TimeAfter(i)
           removed == IF Full(i) THEN Paths \ r.paths ELSE {}
           preserved == Paths \ removed
       IN /\ db' = [body |-> body, cursors |-> cursors, at |-> at]
          /\ published' = [p \in Paths |->
                 IF p \in removed THEN 0 ELSE Max(published[p], body[p])]
          /\ events' = With(IF Full(i) THEN "FullCommitted" ELSE "DeltaCommitted", ~r.skipped)
               \cup With("RetryCommitted", i = Probe /\ ~r.skipped)
               \cup With("BodyRegression", \E p \in preserved: body[p] < db.body[p])
               \cup With("CursorRegression",
                         \E p \in preserved: cursors[p].version < db.cursors[p].version)
               \cup With("SessionTimeRegression", at < db.at)
               \cup With("CursorTimeRegression",
                         \E p \in Paths: cursors[p] # Absent /\ cursors[p].at < db.cursors[p].at)
          /\ runs' = [runs EXCEPT ![i].phase = IF r.skipped THEN "skip" ELSE "committed"]
    /\ UNCHANGED <<fs, clock, audit, siblingFirst>>

\* Report covers the import result and diagnostics emitted under the operation lock.
\* main prints a returned command error after importConfiguredCmd releases the lock.
Report(i) ==
    /\ Reporting(i)
    /\ LET phase == runs[i].phase
       IN /\ runs' = [runs EXCEPT ![i] = FinishedRun(i, IF phase = "rolled-back" THEN "failed" ELSE "done")]
          /\ events' = IF phase = "skip"
                        THEN {"Skipped"} \cup With("MissingBodyOnSkip",
                             \E p \in Paths: db.body[p] < Max(published[p], runs[i].seen[p]))
                        ELSE {}
    /\ UNCHANGED <<fs, clock, db, published, audit, siblingFirst>>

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
    /\ events' = {}

Next ==
    /\ audit = None
    /\ \/ \E p \in Paths: Grow(p)
       \/ \E i \in Actors: Start(i) \/ Scan(i) \/ Capture(i) \/ Index(i)
             \/ FindMissing(i) \/ Hash(i) \/ Read(i) \/ Compare(i) \/ Begin(i)
             \/ Write(i) \/ Rollback(i) \/ Commit(i) \/ Report(i)
       \/ \E tag \in events: Emit(tag)

BodyPreserved == audit # "BodyRegression"
CursorPreserved == audit # "CursorRegression"
SessionTimePreserved == audit # "SessionTimeRegression"
CursorTimePreserved == audit # "CursorTimeRegression"
SkipHasBody == audit # "MissingBodyOnSkip"
Coverage == audit \notin {"Busy", "MixedModeBusy", "BusyWhileReporting", "FileAddedAfterScan",
                          "GrowthAfterRead", "Rollback", "FullCommitted", "DeltaCommitted",
                          "RetryCommitted", "Skipped"}
=============================================================================
