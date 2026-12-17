---
title: "Test msct"
linkTitle: "Test msct"
description: "What msct's tests are, where they live, what data they read, and which of them touch the real machine, with how to run them, add test data, and update the embedded star table."
keywords:
  - msct
  - testing
  - test data
  - go test
weight: 800
---

# Test msct

These pages say what the tests are, where they live, what data they read, and which of them touch the real machine.
They're for anyone who runs `task test` to learn what passed, what was skipped, and why, or who's about to add a test or a fixture.
The facts to look up are in [Test suites](../../reference/test-suites/index.md), [Test data](../../reference/test-data/index.md), and [Reader accuracy](../../reference/reader-accuracy/index.md).

| Page | What you get from it |
|---|---|
| [Test strategy](test-strategy/index.md) | Parity with OpenCV and with the reference program, the race detector, and how captures are kept private |
| [Run the tests](run-tests/index.md) | The whole suite, one package or one test, a short run, the amd64 run, and the Windows-only tests |
| [Add test data](add-test-data/index.md) | A fixture, a drawn scene, a replay session, and goldens |
| [Update the star table](update-star-table/index.md) | How to write the star table's prints again with `MSCT_WRITE_STARS` |
