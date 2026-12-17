---
title: "Make your first verified change"
linkTitle: "First change"
description: "How to make a first change to msct that has passed every check: read the subsystem and its plan phase, keep a replay to compare against, add the test, run the checks, and leave it in the working tree."
keywords:
  - msct
  - contributing
  - replay
  - checks
weight: 300
---

# Make your first verified change

Make your change the verified way, so that you know it does what you meant and changes nothing else that msct counts.
A drawn replay gives you a before and an after to compare, and the checks prove the rest.

## Before you begin

- Set up your Mac as [Set up your development environment](../set-up-development-environment/index.md) describes.
- Know the limits a change is made within, from [Contributor limits](../contributor-limits/index.md).

## Make the change

To make a verified change, follow these steps:

1. Read the page of the subsystem you're about to change, and the phase of [plan.md](../../plan.md) that built it, for the reasons.
   [Project layout](../../reference/project-layout/index.md) names the page for each package.
   Where the plan and the code differ, the code holds.
2. Before you change anything, keep what a replay prints, in the git-ignored `build/` folder:

   ```sh
   GOOS=darwin go run ./tools/replay testdata/replay/session-1x > build/before.txt
   ```

   A replay comes out the same every time (`TestReplayIsDeterministic` in `tools/replay`).
   So a `diff` against the same command after your change shows whether you changed what msct counts.
3. Make the change, with its test in the package's own `_test.go` file.
4. Run the six checks of the done check in [Task targets](../../reference/task-targets/index.md).
5. Leave the change in the working tree.
   No `git add`, no commit: refer to [Contributor limits](../contributor-limits/index.md).

## Next steps

The how-to pages walk through the common kinds of change:

- [Show a new value](../extend-msct/show-new-value/index.md)
- [Add a reader part](../extend-msct/add-reader-part/index.md)
- [Add a command](../extend-msct/add-command/index.md)
- [Add a setting](../extend-msct/add-setting/index.md)
- [Add a port and an adapter](../extend-msct/add-port-and-adapter/index.md)
- [Add a migration](../extend-msct/add-migration/index.md)
- [Add test data](../test-msct/add-test-data/index.md)

## Source files

- `docs/plan.md`: the phase that built each subsystem
- `tools/replay/main_test.go`: `TestReplayIsDeterministic`
- `testdata/replay/session-1x`
- `.gitignore`: the git-ignored `build/` folder
