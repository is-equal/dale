---
name: prove-tests
description: Proves that a test protects its rule, by making on purpose the most likely mistake outside of the project's files and seeing the test fail. Use it when you write a test for an important rule, before you remove a test, after a change to a rule that the project's record of mistakes covers, or when somebody asks whether the tests would notice a defect. Don't use it to measure coverage, to look for defects in general, for code without a rule to protect, or for a rule that the compiler or a checking tool already enforces.
---

# Prove that a test protects its rule

A test that passes proves nothing by itself, because it can also pass when the rule is broken. Break the rule on
purpose, and see which test notices.

## Never do this

- Never make a mistake in code that deletes, overwrites, ends programs, sends or pays, if the mistake makes it reach
  more than before. The mistake runs for real. Make a mistake that only does less, or leave the rule out and say so.
- Never run a mistake with real data, real accounts or a real service. Use the data of the tests.
- Never put the mistake in the project's own files, because an interrupted run leaves it there.
- Never weaken a test or a check to get the result that you want.

## 1. Choose the mistake

1. Write the rule in one sentence, from the docs or from the defect that happened. Without a rule, stop here.
2. Find the one place in the code that keeps the rule.
3. Choose the mistake that a careful person can make there in a normal change. Start with a defect that happened. Then
   try these: a check that is missing, a field that is not copied, an error that is ignored, a limit that is off by
   one, a condition with one case less.
4. Change as little as possible. One mistake breaks one rule, or the result does not say which rule was noticed.

## 2. Make it outside of the project's files

1. Run the test without the mistake. It must pass, because a test that already fails seems to notice everything.
2. Put the mistake in a copy: a build option that replaces a file, or a copy of the project in a temporary folder.
   Check that programs which the test builds or starts also get the changed code.
3. Run only the test of the rule, with a time limit, because a mistake can make a program wait for ever.
4. Delete the copy, and check that the project has no change from the mistake.

## 3. Read the result

| Result | What it means | What to do |
|---|---|---|
| The test fails for the reason of the rule | the rule is protected | keep the test |
| The test fails for another reason | nothing is proved | choose a smaller mistake |
| The code does not compile | no test ran | choose another mistake, unless the compiler is the protection that you want to prove |
| The time ends without a result | nothing is proved | look for a test that fails by its own check |
| The test passes | it does not notice this mistake | run all the tests that can reach the code |
| All the tests pass | a test is missing, or the mistake changes nothing | find an input whose result differs |

If you find that input, write the test with the smallest case. See it fail with the mistake and pass without it. If no
input can show a difference, the mistake is not one: write no test, and choose another mistake.

## 4. Remove a test only with proof

A test can go out in one of these cases:

- Another test notices the same mistakes. Make each mistake that the old test is about, and see the other one fail.
- It notices none. Make the likely mistakes of its rule, and see it pass with all of them. First ask whether the rule
  still matters. If it does, replace the test and do not only remove it.

A test that is slow, or that fails sometimes, is no proof. Write in the report which mistakes you made and which test
noticed each one. If you are not sure, keep the test.

## 5. Keep the record

1. Find where the project records its mistakes on purpose. If it has no such place, suggest a small table with a runner
   beside the tests, and ask before you create it.
2. Give each row the rule, the file, the old text, the new text and the test that must fail.
3. The runner must fail when a test does not notice, when the old text is not there exactly once, when the changed code
   does not compile, and when the test fails without the mistake. If not, an old row looks like a protection.
4. Keep only the rules whose defect costs the most: security, lost data, false success, waits without end. A long table is slow,
   and then nobody runs it.
5. If the code changes and a row is stale, write the same mistake for the new code. Remove the row only if the rule is
   gone, or if the compiler or a tool now refuses the mistake.

## How to know that it worked

The test passes without the mistake and fails with it, the project's files have no trace of the mistake, and your
report names the rule, the mistake and the test.
