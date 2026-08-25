// Main entry point for the standalone Yardius product (yardius.app).
// The app id stays `yardius` (the extension id registered with the Sneat
// platform, and also the brand of this standalone surface).
import { provideZonelessChangeDetection } from '@angular/core';
import { bootstrapApplication } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import {
  getStandardSneatProviders,
  provideAppInfo,
  provideRolesByType,
} from '@sneat/app';
import type { SneatApp } from '@sneat/core';
import { authRoutes } from '@sneat/auth-ui';
import { provideYardius } from '@sneat/extension-yardius';
import { App } from './app/app';
import { appRoutes } from './app/app.routes';
import { yardiusAppEnvironmentConfig } from './environments/environment';
import { registerIonicons } from './register-ionicons';

bootstrapApplication(App, {
  providers: [
    provideZonelessChangeDetection(),
    ...getStandardSneatProviders(yardiusAppEnvironmentConfig),
    // Bind the contract tokens (YARDIUS_FRIENDSHIP_SERVICE, YARDIUS_LISTING_SERVICE,
    // …) to their concrete implementations. The app is the composition root and
    // owns runtime composition.
    ...provideYardius(),
    // `as SneatApp`: the `yardius` appId isn't in @sneat/core's SneatApp union
    // yet. Remove the cast once @sneat/core allows any string (or once the
    // `yardius` id is registered there).
    provideAppInfo({ appId: 'yardius' as SneatApp, appTitle: 'Yardius' }),
    provideRouter([...appRoutes, ...authRoutes]),
    provideRolesByType(undefined),
  ],
}).catch((err) => console.error(err));

registerIonicons();
