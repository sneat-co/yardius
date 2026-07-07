import { appEnvironmentConfig } from '@sneat/app';
import { IEnvironmentConfig } from '@sneat/core';

// Single environment for the standalone yardius.app host — fail-safe by
// construction. appEnvironmentConfig returns this production config on every
// deployed domain and the Firebase emulator config only on localhost (decided
// at runtime from the hostname). No environment.prod.ts / fileReplacements: a
// mis-built or mis-deployed bundle can never point real users at the emulator.
//
// Reuses the shared sneat production Firebase project (sneat-eur3-1) — the
// standalone product shares auth (Sneat auth), spaces and Firestore with the
// rest of the sneat ecosystem: NO separate account or people database.
// yardius.app needs to be added to the Sneat platform allowed-origins list
// (sneat-go pkg/sneatmain) before sign-in works there — see the coordinator
// notes in this app's deploy setup.
export const yardiusAppEnvironmentConfig: IEnvironmentConfig =
  appEnvironmentConfig({
    production: true,
    agents: {},
    firebaseConfig: {
      projectId: 'sneat-eur3-1',
      appId: '1:588648831063:web:303af7e0c5f8a7b10d6b12',
      apiKey: 'AIzaSyCeQu1WC182yD0VHrRm4nHUxVf27fY-MLQ',
      // authDomain intentionally omitted: appEnvironmentConfig defaults it to the
      // current origin, so sign-in stays same-origin whether the app is served at
      // yardius.app, a *.web.app host, or a preview channel. (The apex domain
      // must be a Firebase Auth authorized domain serving /__/auth/handler.)
      messagingSenderId: '588648831063',
      measurementId: 'G-TYBDTV738R',
    },
    // Full-page redirect sign-in is the robust default for a freshly-deployed
    // domain. BaseAppComponent completes it via getRedirectResult().
    signInMethod: 'redirect',
    // GA4 for yardius.app — the app reports to the SAME per-domain property/stream
    // as the yardius.app marketing landing (every hit tagged surface=app). Sends
    // via gtag through the shared analytics fan-out (see provideSneatAnalytics).
    googleAnalytics: { measurementId: 'G-DW2RYNNYYT' },
  });
