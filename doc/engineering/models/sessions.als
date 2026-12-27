// Models: ../12_SESSIONS.md, ../03_DOMAIN.md
// Checks: C-03, C-04, C-05, C-06, J-01, J-02, J-03, J-05, EP-02

module sessions

sig Profile {}
sig ScratchDir {}
sig Client {}

sig Session {
  var profile: lone Profile,
  var scratch: lone ScratchDir,
  var clients: set Client
}

one sig Gateway {
  var sessions: set Session,
  var pinned: set Session,
  var scratchExists: set ScratchDir,
  var profileExists: set Profile
}

pred init {
  no Gateway.sessions
  no Gateway.pinned
  no Gateway.scratchExists
  all s: Session | no s.profile and no s.scratch and no s.clients
}

pred frameSession[s: Session] {
  s.profile' = s.profile
  s.scratch' = s.scratch
  s.clients' = s.clients
}

pred freeClient[c: Client] {
  all s: Gateway.sessions | c not in s.clients
}

pred connectNewEphemeral[s: Session, c: Client, d: ScratchDir] {
  s not in Gateway.sessions
  freeClient[c]
  d not in Gateway.scratchExists
  Gateway.sessions' = Gateway.sessions + s
  Gateway.pinned' = Gateway.pinned
  Gateway.scratchExists' = Gateway.scratchExists + d
  Gateway.profileExists' = Gateway.profileExists
  no s.profile'
  s.scratch' = d
  s.clients' = c
  all other: Session - s | frameSession[other]
}

pred connectNewDurable[s: Session, c: Client, p: Profile] {
  s not in Gateway.sessions
  freeClient[c]
  no other: Gateway.sessions | other.profile = p
  Gateway.sessions' = Gateway.sessions + s
  Gateway.pinned' = Gateway.pinned
  Gateway.scratchExists' = Gateway.scratchExists
  Gateway.profileExists' = Gateway.profileExists + p
  s.profile' = p
  no s.scratch'
  s.clients' = c
  all other: Session - s | frameSession[other]
}

pred attachExisting[s: Session, c: Client] {
  s in Gateway.sessions
  freeClient[c]
  Gateway.sessions' = Gateway.sessions
  Gateway.pinned' = Gateway.pinned
  Gateway.scratchExists' = Gateway.scratchExists
  Gateway.profileExists' = Gateway.profileExists
  s.profile' = s.profile
  s.scratch' = s.scratch
  s.clients' = s.clients + c
  all other: Session - s | frameSession[other]
}

pred launchPinnedEphemeral[s: Session, d: ScratchDir] {
  s not in Gateway.sessions
  d not in Gateway.scratchExists
  Gateway.sessions' = Gateway.sessions + s
  Gateway.pinned' = Gateway.pinned + s
  Gateway.scratchExists' = Gateway.scratchExists + d
  Gateway.profileExists' = Gateway.profileExists
  no s.profile'
  s.scratch' = d
  no s.clients'
  all other: Session - s | frameSession[other]
}

pred launchPinnedDurable[s: Session, p: Profile] {
  s not in Gateway.sessions
  no other: Gateway.sessions | other.profile = p
  Gateway.sessions' = Gateway.sessions + s
  Gateway.pinned' = Gateway.pinned + s
  Gateway.scratchExists' = Gateway.scratchExists
  Gateway.profileExists' = Gateway.profileExists + p
  s.profile' = p
  no s.scratch'
  no s.clients'
  all other: Session - s | frameSession[other]
}

pred pinExisting[s: Session] {
  s in Gateway.sessions
  s not in Gateway.pinned
  Gateway.sessions' = Gateway.sessions
  Gateway.pinned' = Gateway.pinned + s
  Gateway.scratchExists' = Gateway.scratchExists
  Gateway.profileExists' = Gateway.profileExists
  all other: Session | frameSession[other]
}

pred disconnect[s: Session, c: Client] {
  s in Gateway.sessions
  c in s.clients
  Gateway.profileExists' = Gateway.profileExists
  Gateway.pinned' = Gateway.pinned
  (some (s.clients - c) or s in Gateway.pinned) => {
    Gateway.sessions' = Gateway.sessions
    Gateway.scratchExists' = Gateway.scratchExists
    s.profile' = s.profile
    s.scratch' = s.scratch
    s.clients' = s.clients - c
  } else {
    Gateway.sessions' = Gateway.sessions - s
    Gateway.scratchExists' = Gateway.scratchExists - s.scratch
    no s.profile'
    no s.scratch'
    no s.clients'
  }
  all other: Session - s | frameSession[other]
}

pred interceptBrowserClose[s: Session, c: Client] {
  disconnect[s, c]
}

pred terminate[s: Session] {
  s in Gateway.sessions
  Gateway.sessions' = Gateway.sessions - s
  Gateway.pinned' = Gateway.pinned - s
  Gateway.scratchExists' = Gateway.scratchExists - s.scratch
  Gateway.profileExists' = Gateway.profileExists
  no s.profile'
  no s.scratch'
  no s.clients'
  all other: Session - s | frameSession[other]
}

pred shutdownAll {
  some Gateway.sessions
  no Gateway.sessions'
  no Gateway.pinned'
  no Gateway.scratchExists'
  Gateway.profileExists' = Gateway.profileExists
  all s: Session | no s.profile' and no s.scratch' and no s.clients'
}

pred deleteProfile[p: Profile] {
  p in Gateway.profileExists
  no s: Gateway.sessions | s.profile = p
  Gateway.sessions' = Gateway.sessions
  Gateway.pinned' = Gateway.pinned
  Gateway.scratchExists' = Gateway.scratchExists
  Gateway.profileExists' = Gateway.profileExists - p
  all s: Session | frameSession[s]
}

pred stutter {
  Gateway.sessions' = Gateway.sessions
  Gateway.pinned' = Gateway.pinned
  Gateway.scratchExists' = Gateway.scratchExists
  Gateway.profileExists' = Gateway.profileExists
  all s: Session | frameSession[s]
}

fact traces {
  init
  always (
    (some s: Session, c: Client, d: ScratchDir | connectNewEphemeral[s, c, d]) or
    (some s: Session, c: Client, p: Profile | connectNewDurable[s, c, p]) or
    (some s: Session, c: Client | attachExisting[s, c]) or
    (some s: Session, d: ScratchDir | launchPinnedEphemeral[s, d]) or
    (some s: Session, p: Profile | launchPinnedDurable[s, p]) or
    (some s: Session | pinExisting[s]) or
    (some s: Session, c: Client | disconnect[s, c]) or
    (some s: Session, c: Client | interceptBrowserClose[s, c]) or
    (some s: Session | terminate[s]) or
    (some p: Profile | deleteProfile[p]) or
    shutdownAll or
    stutter
  )
}

run ephemeralLifecycle {
  some s: Session, c: Client, d: ScratchDir |
    connectNewEphemeral[s, c, d] and
    after (disconnect[s, c] and after (no Gateway.sessions and no Gateway.scratchExists))
} for 3 but 4 steps expect 1

run durableReuseAcrossSessions {
  some disj s1, s2: Session, c1, c2: Client, p: Profile |
    connectNewDurable[s1, c1, p] and
    after (disconnect[s1, c1] and after (connectNewDurable[s2, c2, p]))
} for 3 but 5 steps expect 1

run sharedSessionSurvivesClose {
  some s: Session, disj c1, c2: Client, d: ScratchDir |
    connectNewEphemeral[s, c1, d] and
    after (attachExisting[s, c2] and after (interceptBrowserClose[s, c1] and after (s in Gateway.sessions and c2 in s.clients)))
} for 3 but 5 steps expect 1

run pinnedSurvivesZeroClients {
  some s: Session, c: Client, p: Profile |
    launchPinnedDurable[s, p] and
    after (attachExisting[s, c] and after (disconnect[s, c] and after (s in Gateway.sessions and no s.clients and terminate[s])))
} for 3 but 6 steps expect 1

run deleteUnusedProfile {
  some s: Session, p: Profile |
    launchPinnedDurable[s, p] and
    after (terminate[s] and after deleteProfile[p])
} for 3 but 5 steps expect 1

assert exclusiveDurableProfile {
  always (all disj s1, s2: Gateway.sessions | no (s1.profile & s2.profile))
}
check exclusiveDurableProfile for 3 but 6 steps expect 0

assert noUnpinnedOrphanSession {
  always (all s: Gateway.sessions | s in Gateway.pinned or some s.clients)
}
check noUnpinnedOrphanSession for 3 but 6 steps expect 0

assert ephemeralScratchCleanedUp {
  always (Gateway.scratchExists = Gateway.sessions.scratch)
}
check ephemeralScratchCleanedUp for 3 but 6 steps expect 0

assert storagePartition {
  always (all s: Gateway.sessions |
    (one s.profile and no s.scratch) or (no s.profile and one s.scratch)
  )
}
check storagePartition for 3 but 6 steps expect 0

assert sessionsNeverDeleteProfiles {
  always ((no p: Profile | deleteProfile[p]) implies Gateway.profileExists in Gateway.profileExists')
}
check sessionsNeverDeleteProfiles for 3 but 6 steps expect 0

assert activeSessionProfileExists {
  always (all s: Gateway.sessions | s.profile in Gateway.profileExists)
}
check activeSessionProfileExists for 3 but 6 steps expect 0

assert closeNeverKillsSharedSession {
  always (all s: Gateway.sessions, c: Client |
    (interceptBrowserClose[s, c] and some (s.clients - c)) implies s in Gateway.sessions'
  )
}
check closeNeverKillsSharedSession for 3 but 6 steps expect 0

assert pinnedStaysAliveOnDisconnect {
  always (all s: Gateway.sessions, c: Client |
    (disconnect[s, c] and s in Gateway.pinned) implies s in Gateway.sessions'
  )
}
check pinnedStaysAliveOnDisconnect for 3 but 6 steps expect 0
