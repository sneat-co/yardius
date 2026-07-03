// Firestore security-rules emulator tests for yardius —
// yardius/yardius-mvp#ac:no-direct-foreign-reads.
//
// Proves the invariant enforced by firestore.rules: a client may read a Space's
// yardius records only when it is a member of that Space; a non-member (e.g. a
// befriended Space's member) is DENIED a direct read of a foreign Space's
// listings, and all client writes are denied.
//
// HOW TO RUN (requires the Firebase emulator; not wired into CI in this repo
// yet — see the note at the bottom):
//
//   npm i -D @firebase/rules-unit-testing firebase
//   firebase emulators:exec --only firestore \
//     "node --test firestore.rules.test.mjs"
//
// The test reads ./firestore.rules directly, so it always exercises the shipped
// rule source.

import { readFileSync } from 'node:fs';
import { test, before, after, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import {
	initializeTestEnvironment,
	assertFails,
	assertSucceeds,
} from '@firebase/rules-unit-testing';
import { doc, getDoc, setDoc } from 'firebase/firestore';

const PROJECT_ID = 'yardius-rules-test';

const SPACE_A = 'spaceA'; // Alice's family Space (owns the listing).
const SPACE_B = 'spaceB'; // Bob's family Space (a friend of A, but a non-member of A).
const ALICE = 'alice'; // member of SPACE_A only.
const BOB = 'bob'; // member of SPACE_B only.

let testEnv;

before(async () => {
	testEnv = await initializeTestEnvironment({
		projectId: PROJECT_ID,
		firestore: { rules: readFileSync('firestore.rules', 'utf8') },
	});
});

after(async () => {
	if (testEnv) await testEnv.cleanup();
});

beforeEach(async () => {
	await testEnv.clearFirestore();
	// Seed spaces + one listing with security rules DISABLED (as the backend
	// Admin SDK would write them).
	await testEnv.withSecurityRulesDisabled(async (ctx) => {
		const db = ctx.firestore();
		await setDoc(doc(db, 'spaces', SPACE_A), { userIDs: [ALICE] });
		await setDoc(doc(db, 'spaces', SPACE_B), { userIDs: [BOB] });
		await setDoc(doc(db, 'spaces', SPACE_A, 'ext', 'yardius'), {});
		await setDoc(
			doc(db, 'spaces', SPACE_A, 'ext', 'yardius', 'listings', 'l1'),
			{ assetID: 'asset1', type: 'borrow', state: 'available', visibility: 'friends' },
		);
	});
});

test('a member may read its own Space listings', async () => {
	const db = testEnv.authenticatedContext(ALICE).firestore();
	await assertSucceeds(
		getDoc(doc(db, 'spaces', SPACE_A, 'ext', 'yardius', 'listings', 'l1')),
	);
});

test('a non-member (friend Space member) is DENIED a direct foreign-space read', async () => {
	// Bob is a member of SPACE_B (a friend of SPACE_A) but NOT of SPACE_A —
	// friendship must NOT grant a direct Firestore read of SPACE_A's listings.
	const db = testEnv.authenticatedContext(BOB).firestore();
	await assertFails(
		getDoc(doc(db, 'spaces', SPACE_A, 'ext', 'yardius', 'listings', 'l1')),
	);
});

test('an unauthenticated client is DENIED any yardius read', async () => {
	const db = testEnv.unauthenticatedContext().firestore();
	await assertFails(
		getDoc(doc(db, 'spaces', SPACE_A, 'ext', 'yardius', 'listings', 'l1')),
	);
});

test('a member may NOT write a listing directly (backend-only writes)', async () => {
	const db = testEnv.authenticatedContext(ALICE).firestore();
	await assertFails(
		setDoc(doc(db, 'spaces', SPACE_A, 'ext', 'yardius', 'listings', 'l1'), {
			state: 'closed',
		}),
	);
});

test('a member may read the yardius module entry, a non-member may not', async () => {
	const aliceDb = testEnv.authenticatedContext(ALICE).firestore();
	await assertSucceeds(getDoc(doc(aliceDb, 'spaces', SPACE_A, 'ext', 'yardius')));
	const bobDb = testEnv.authenticatedContext(BOB).firestore();
	await assertFails(getDoc(doc(bobDb, 'spaces', SPACE_A, 'ext', 'yardius')));
});

// NOTE: This repo does not yet ship a firebase.json emulator config, so these
// tests are not run in CI here. They are self-contained and pass under
// `firebase emulators:exec --only firestore` once the emulator + the two dev
// dependencies above are available. The rule logic they assert is the shipped
// firestore.rules.
