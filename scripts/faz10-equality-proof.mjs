// FAZ 10 equality proofs: old hand-copied lists (extracted mechanically from
// the pinned pre-FAZ-10C base below) vs the new generated vocabulary
// (frontend/src/lib/vocab.generated.ts + the TrackingBox derivation from the
// bindings enum). Run from repo root:
//   node scripts/faz10-equality-proof.mjs
// The base is pinned (not HEAD) because HEAD moves forward: after the FAZ 10C
// commit the old hand-copied lists no longer exist at HEAD. To re-verify a
// future genvocab change, pin BASE to the commit just before that change.
import { execSync } from "node:child_process";
import { readFileSync } from "node:fs";

const BASE = "f27ff49"; // pre-FAZ-10C: last commit with the old hand-copied lists
const head = (p) => execSync(`git show ${BASE}:${p}`, { encoding: "utf8" });
const now = (p) => readFileSync(p, "utf8");
const quotes = (s) => [...s.matchAll(/"([^"]*)"/g)].map((m) => m[1]);
const eq = (a, b) => JSON.stringify(a) === JSON.stringify(b);
const setEq = (a, b) => eq([...a].sort(), [...b].sort());

let fail = 0;
function check(name, oldList, newList, { orderMatters = true } = {}) {
  const ok = orderMatters ? eq(oldList, newList) : setEq(oldList, newList);
  if (!ok) fail++;
  console.log(`${ok ? "PASS" : "FAIL"}  ${name}`);
  console.log(`      eski: ${JSON.stringify(oldList)}`);
  console.log(`      yeni: ${JSON.stringify(newList)}${orderMatters ? "" : "  (sıra farkı belgeli UI policy)"}`);
}

// ---- new generated values -------------------------------------------------
const vocab = now("frontend/src/lib/vocab.generated.ts");
const gen = (name) => {
  const m = vocab.match(new RegExp(`export const ${name}(?:: [^=]+)? = \\[([^\\]]*)\\]`));
  if (!m) throw new Error(`generated ${name} not found`);
  return quotes(m[1]);
};
const genObj = (name) => {
  const m = vocab.match(new RegExp(`export const ${name} = \\{([^}]*)\\}`));
  if (!m) throw new Error(`generated ${name} not found`);
  return [...m[1].matchAll(/(\w+): "([^"]*)"/g)].map((x) => [x[1], x[2]]);
};
const genNum = (name) => Number(vocab.match(new RegExp(`export const ${name} = (\\d+);`))[1]);

// ---- 1. CAREER STAGE -------------------------------------------------------
const oldStageTs = head("frontend/src/lib/stage.ts");
const oldUnion = quotes(oldStageTs.match(/export type Stage = ([^;]+);/)[1]);
const oldOnboarding = head("frontend/src/features/onboarding/Onboarding.tsx");
const oldStageOrder = quotes(oldOnboarding.match(/const stageOrder[^=]*= \[([^\]]*)\]/)[1]);
const oldStudentLike = quotes(oldOnboarding.match(/const studentLike = ([^;]+);/)[1]);
const oldGuardRule = quotes(oldStageTs.match(/studentMode: stage === ([^,]+),/)[1]);
check("1a. Stage union (stage.ts) == careerStages", oldUnion, gen("careerStages"));
check("1b. Onboarding stageOrder == careerStages", oldStageOrder, gen("careerStages"));
check("1c. Onboarding studentLike kuralı == studentStages", [...new Set(oldStudentLike)], gen("studentStages"));
check("1d. stage.ts guardInfo studentMode kuralı == studentStages", [...new Set(oldGuardRule)], gen("studentStages"));

// ---- 2. EMPLOYMENT TYPE / REMOTE ------------------------------------------
const oldFilterPanel = head("frontend/src/features/inbox/FilterPanel.tsx");
const oldTypeOrder = quotes(oldFilterPanel.match(/const typeOrder = \[([^\]]*)\]/)[1]);
const oldRemoteOrder = quotes(oldFilterPanel.match(/const remoteOrder = \[([^\]]*)\]/)[1]);
const oldSections = head("frontend/src/features/profile/sections.tsx");
const oldTypeChoices = quotes(oldSections.match(/const typeChoices = \[([^\]]*)\]/)[1]);
const oldOnboardingTypes = quotes(oldOnboarding.match(/const typeOrder = \[([^\]]*)\]/)[1]);
check("2a. FilterPanel typeOrder == employmentTypes", oldTypeOrder, gen("employmentTypes"));
check("2b. Onboarding typeOrder == prefEmploymentTypes", oldOnboardingTypes, gen("prefEmploymentTypes"));
check("2c. sections typeChoices == prefEmploymentTypes", oldTypeChoices, gen("prefEmploymentTypes"));
check("2d. FilterPanel remoteOrder == remoteValues (KüME; sıra UI policy)", oldRemoteOrder, gen("remoteValues"), { orderMatters: false });
// remote display order must be unchanged in the new FilterPanel
const newFilterPanel = now("frontend/src/features/inbox/FilterPanel.tsx");
const newRemoteOrder = quotes(newFilterPanel.match(/const remoteOrder = \[([^\]]*)\]/)[1]);
check("2e. remoteOrder display sırası korunmuş", oldRemoteOrder, newRemoteOrder);

// ---- 3. USERSTATE ----------------------------------------------------------
const oldTrackingBox = head("frontend/src/features/tracker/TrackingBox.tsx");
const oldStateValues = quotes(oldTrackingBox.match(/const stateValues = \[([^\]]*)\]/)[1]);
// new derivation, recomputed from the bindings enum exactly as TrackingBox does
const bindings = now("frontend/bindings/github.com/batuhankiskac/vardiya/internal/model/models.ts");
const enumBlock = bindings.match(/export enum UserState \{([^}]*)\}/)[1];
const enumPairs = [...enumBlock.matchAll(/(\w+) = "([^"]*)"/g)].map((m) => [m[1], m[2]]);
const enumValues = enumPairs.map((p) => p[1]);
const hidden = enumPairs.find((p) => p[0] === "StateHidden")[1];
const derived = [...enumValues.filter((v) => v !== "" && v !== hidden), hidden];
check("3a. TrackingBox stateValues == enum türevi (hidden son)", oldStateValues, derived);

// ---- 4. ADDABLE ATS --------------------------------------------------------
const oldLabels = head("frontend/src/lib/labels.ts");
const oldAddable = [...oldLabels.matchAll(/\{ value: "([^"]+)", label:/g)].map((m) => m[1]);
check("4a. labels addableATS değerleri == userATS", oldAddable, gen("userATS"));
// new labels.ts must still produce the same runtime list (values in userATS order)
const newLabels = now("frontend/src/lib/labels.ts");
const metaKeys = [...newLabels.matchAll(/^  (\w+): \{ label:/gm)].map((m) => m[1]);
check("4b. addableATSMeta anahtarları == userATS (guard)", gen("userATS"), metaKeys);

// ---- 5. LANG LEVEL (CEFR) --------------------------------------------------
const oldLangLevels = quotes(oldLabels.match(/export const langLevelOptions = \[([^\]]*)\]/)[1]);
check("5a. langLevelOptions == [\"\", ...cefrLevels]", oldLangLevels, ["", ...gen("cefrLevels")]);

// ---- 6. PROGRAM STATE / STATUS ---------------------------------------------
// old comparison literals per domain, from the pinned base (see header)
const oldProgFiles = ["features/today/TodayPage.tsx", "features/programs/ListView.tsx", "features/programs/ProgramsPage.tsx", "features/programs/TimelineView.tsx", "features/programs/ProgramBadge.tsx", "features/programs/ProgramDetail.tsx"];
let oldStateLits = new Set(), oldStatusLits = new Set();
for (const f of oldProgFiles) {
  const src = head("frontend/src/" + f);
  for (const m of src.matchAll(/(?:it|v)\.state === "([^"]+)"/g)) oldStateLits.add(m[1]);
  for (const m of src.matchAll(/(?:it|link)\.tracking\.status === "([^"]+)"|link\.status === "([^"]+)"/g)) oldStatusLits.add(m[1] ?? m[2]);
}
const newStateObj = genObj("programState");
const newStatusObj = genObj("programStatus");
check("6a. eski state literal'ları == programState değerleri (küme)", [...oldStateLits].sort(), newStateObj.map((p) => p[1]).filter((v) => oldStateLits.has(v)).sort());
check("6b. eski status literal'ları == programStatus değerleri (küme)", [...oldStatusLits].sort(), newStatusObj.map((p) => p[1]).filter((v) => oldStatusLits.has(v)).sort());
// every replaced comparison must now reference the generated constant with the same string
let bad = [];
for (const f of oldProgFiles) {
  const src = now("frontend/src/" + f);
  for (const m of src.matchAll(/(?:it|v)\.state === programState\.(\w+)/g)) {
    const v = newStateObj.find((p) => p[0] === m[1])?.[1];
    if (v === undefined || !oldStateLits.has(v)) bad.push(`${f}: programState.${m[1]}`);
  }
  for (const m of src.matchAll(/(?:it\.tracking|link)\.status === programStatus\.(\w+)/g)) {
    const v = newStatusObj.find((p) => p[0] === m[1])?.[1];
    if (v === undefined || !oldStatusLits.has(v)) bad.push(`${f}: programStatus.${m[1]}`);
  }
  if (/\.state === "|\.status === "/.test(src)) bad.push(`${f}: hâlâ ham literal var`);
}
console.log(`${bad.length === 0 ? "PASS" : "FAIL"}  6c. tüm karşılaştırmalar üretilmiş sabitlere bağlı, değerler aynı${bad.length ? " — " + bad.join("; ") : ""}`);
if (bad.length) fail++;

// ---- 7. MAX_PAGE -----------------------------------------------------------
const oldUseJobs = head("frontend/src/features/inbox/useJobs.ts");
const oldMaxPage = Number(oldUseJobs.match(/const MAX_PAGE = (\d+);/)[1]);
check("7a. useJobs MAX_PAGE == maxPageSize", [oldMaxPage], [genNum("maxPageSize")]);
const newUseJobs = now("frontend/src/features/inbox/useJobs.ts");
console.log(`${/MAX_PAGE/.test(newUseJobs) ? "FAIL" : "PASS"}  7b. useJobs.ts'te MAX_PAGE kalıntısı yok`);
if (/MAX_PAGE/.test(newUseJobs)) fail++;

console.log(fail === 0 ? "\nTÜM EŞİTLİK KANITLARI PASS" : `\n${fail} KANIT FAIL`);
process.exit(fail === 0 ? 0 : 1);
