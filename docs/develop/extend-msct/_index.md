---
title: "Extend msct"
menuTitle: "Extend msct"
description: "Recipes for the common changes to msct, each from the first file to the last check: a new value, reader part, command, setting, port and adapter, migration, pixel operation, or tunable."
keywords:
  - msct
  - how-to
  - recipes
  - development
weight: 900
---

# Extend msct

These pages are recipes for the common changes, each from the first file to the last check.
Test data and the star table have their own recipes in [Test msct](../test-msct/_index.md).

| Page | What you get from it |
|---|---|
| [Show a new value](show-new-value/index.md) | A new number or text on the card, in the log, or in the headless line |
| [Add a reader part](add-reader-part/index.md) | A new thing read off the frame at every look |
| [Add a command](add-command/index.md) | A new write from the overlay or a hotkey |
| [Add a setting](add-setting/index.md) | A new stored setting |
| [Add a port and an adapter](add-port-and-adapter/index.md) | A new secondary port with its adapter and platform pair |
| [Add a migration](add-migration/index.md) | A schema change, before and after the first release |
| [Add a pixel operation](add-pixel-operation/index.md) | A new image operation in `internal/pixel`, with its goldens |
| [Change a tunable](change-tunable/index.md) | A new value for a threshold in `domain.Rules`, compared on a drawn replay |
