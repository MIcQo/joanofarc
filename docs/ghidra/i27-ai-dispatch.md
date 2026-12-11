# i27: AI dispatch audit (types 1/2 tasks, type 6/7 task 8)

## Fixed (internal/ai/dispatch.go type12Task)
Per g5 section B, type 1 (0x531F90) no-ops tasks 3 (RECRUIT) and 4 (HELP) and engages 9 (SCOUT). Type 2 (0x5322C0) is the reverse: tasks 0, 3, 4 go to 0x536390 (engage) and 9 falls to the default no-op. The Go code previously shared one switch (RECRUIT/HELP no-op, SCOUT engage) for both. Test: internal/ai/dispatch_type12_test.go.

## Search "L" (internal/engine/ai_play.go)
aiRuntime.Search now routes filter L to searchForUnit (-1 for no leader or self, else the leader when alive and in range). Before it returned 0, so every grouped unit hit the leaderPreamble FOLLOW_FORMATION branch. Test: internal/engine/ai_leader_search_test.go (needs JOA_DATA_DIR).

## Task 8 on types 6 and 7 (not the generic engage): finding, not implemented
Handlers 0x540C10 (type 6) and 0x5425D0 (type 7) are not the generic archer engage (`engageArcher`) the Go code routes them to. Decompiled body (identical shape; 7 uses ENGLISH_EX_ARCHER_CAPTAIN and calls 0x5432A0):
1. set_unit_attack_behaviour(u, "NEAREST_ARCHER"); e = search(u, 0x45 'E', range from 0x652190(u,1), flags 0x41).
2. If the unit's type name (via +0x3B type record) is not "ENGLISH_EX_ARCHER" (7: "..._CAPTAIN"), two extra searches with filters "EGC" and "EK" (DAT_009d7e00 / 009d7dfc) using range 0x65B280(u,2,0) fill local_18.
3. If e or local_18: mode "ATTACK"; if neither: mode "ACTIVE".
4. If the attack-mode test (0x651590) holds: for e (when 0x5130A0(e)==0) queue order via 0x652EE0 + 0x661340(u,10,3,...) then call the type handler 0x541270 (7: 0x5432A0) with (1,e); for local_18 likewise with (2,local_18). 0x541270 is a rate limiter: if rand(10) < 0x511F80() it stores 0x511E70() at +0x2DF and queues order 2 (param 1 or 2, target) prio 2 with timeout 0x5DC.
Always returns 1. Needs helpers 0x652EE0, 0x653000, 0x5130A0, 0x511F80/511E70 decoded before it can be ported; left routed to the generic engage ([U]).
