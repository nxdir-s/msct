---
title: "Grant the Screen Recording permission"
linkTitle: "Grant Screen Recording"
description: "How to allow msct to take pictures of the game's window under macOS Screen Recording, and how to keep or renew that grant after you rebuild the ad-hoc signed app bundle."
keywords:
  - msct
  - permissions
  - macOS
  - signing
weight: 200
---

# Grant the Screen Recording permission

msct takes pictures of the game's window, so macOS asks for **Screen Recording** the first time it looks.
Nothing else is needed.
Hotkeys use Carbon's `RegisterEventHotKey`, which needs no Accessibility or Input Monitoring permission.

## Allow msct to record the screen

To grant the Screen Recording permission, follow these steps:

1. Open msct, and wait for macOS to ask for **Screen Recording**.
2. Go to **System Settings** > **Privacy & Security** > **Screen & System Audio Recording**.
3. Allow msct.
   For `task run` and the tools, allow the terminal you started it from instead.
4. Quit msct, and open it again.
   A grant reaches only processes started after it.

## Allow msct again after a rebuild

macOS remembers the grant by the app's code signature.
An ad-hoc signature changes with every build.
So a rebuilt `msct.app` may be asked again, or may appear twice in the list.

To allow a rebuilt msct, follow these steps:

1. Remove the old entry from the list.
2. Allow the new one.
3. Reopen msct.

## Keep one grant across rebuilds

To keep one grant across rebuilds, sign with a stable identity of your own instead of ad hoc.
msct's own build never touches your keychain.

To sign msct with your own identity, follow these steps:

1. Once, create a self-signed code-signing certificate in Keychain Access: **Certificate Assistant** > **Create a Certificate**, type **Code Signing**.
2. Build with `task app`.
3. Re-sign the bundle with your certificate:

   ```sh
   codesign --force --sign "Your Certificate Name" build/msct.app
   ```

## Next steps

- [Start your first session](../start-first-session/index.md)
- [Troubleshoot common problems](../../troubleshoot/troubleshoot-common-problems/index.md), if the card says "No permission"
