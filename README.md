# Stuyou OS

An open source desktop by Stuyou, made in Addu City, Maldives.

Stuyou OS is an early design demo (version 0.2). It runs in a browser and looks and works like an operating system: windows, a taskbar, a start menu and its own program type, `.ipoexe`. It does not replace Windows. The plan is to build the full system on Linux.

## What it has

- Files, Notes, Calculator, Terminal, Paint and Settings
- A Games folder with shortcuts to [Syllabi Games](https://www.syllabi.mv/games?play) and [Meeru Rider](https://play.meeruridergame.com/). Both are separate websites, not part of Stuyou OS
- Three wallpapers, light and dark mode, and an optional lock screen password
- App Maker, which turns an HTML page into an `.ipoexe` program
- With the Windows helper: your real folders, your installed programs and your VPN

## Start it

**Quick look:** download `index.html` and open it in Chrome or Edge.

**Install it on Windows:** download [stuyou-os-setup.exe](https://stuyou-os.vercel.app/apps/stuyou-os/stuyou-os-setup.exe) and open it. It is not signed yet, so Windows may show a warning. To remove Stuyou OS, use Windows Settings, under Apps.

**Without the installer (Windows):**

1. Install [Python 3](https://www.python.org/downloads/). During setup, tick "Add python.exe to PATH".
2. Press the green **Code** button on this page, then **Download ZIP**, and extract it.
3. Double-click `Start Stuyou OS.bat` and keep the black window open.

Press F11 to turn full screen on or off.

## Updates

Stuyou's own `stuyou-os.exe` and Android app update themselves. When they are open, they ask stuyou-os.vercel.app for a newer version, download it, and use it the next time they start. The website sees your internet address when they ask, as with any visit. Every update is signed, and an update without Stuyou's signature is refused. In the Android app this renews the desktop itself. Rare changes to the app around it need a new `.apk`.

Versions that you build yourself do not update themselves. The helper with Python does not either.

## Your files can disappear

Files you make in Stuyou OS are saved only in your browser. You lose them if you clear the browser's data or close a private window. They also do not follow you to another browser or computer. Do not keep your only copy of anything important here. On the website, you can sign in to Cloud to save them online.

Your real files on your computer are not affected.

## Files

| File | What it does |
|---|---|
| `index.html` | The whole desktop |
| `stuyou_os.py` | The Windows helper. It uses only what comes with Python |
| `Start Stuyou OS.bat` | Starts the helper |
| `apps/stuyou-os/stuyou-os.exe` | Stuyou OS for Windows in one file. It needs no Python |
| `release.py` | Makes a new release that installed copies download by themselves |
| `windows/` | The code of that program and its installer. `python3 windows/build.py` builds both |
| `examples/` | A sample `.ipoexe` program |
| `supabase.sql` | Optional setup for cloud saving |

## The `.ipoexe` format

An `.ipoexe` file is JSON text:

```json
{
  "ipoexe": 1,
  "name": "My App",
  "version": "1.0",
  "width": 420,
  "height": 600,
  "icon": "data:image/png;base64,...",
  "html": "<!DOCTYPE html>..."
}
```

`ipoexe`, `name` and `html` are needed. The others are optional. Programs run in a sandbox, so they cannot read your files, your account or the helper. When a program sets an iframe's `src` to a website, Stuyou OS shows that website with its own storage, so sign-ins can work. The website cannot reach Stuyou OS either. To make a shortcut to an installed Windows program, use `"program": "Microsoft Word"` instead of `html`.

## Cloud saving

**On [stuyou-os.vercel.app](https://stuyou-os.vercel.app):** make an account in the Cloud app to save your files online and open them on another computer. The files are kept on Stuyou's server, and the people who run it could see them, so do not save passwords or secrets. You can delete your cloud files at any time in the Cloud app.

`stuyou-os.exe` from this page uses the same Cloud.

**In your own copy:** cloud saving is off. To turn it on, make your own [Supabase](https://supabase.com) project and run `supabase.sql` in its SQL editor. Then put your project address and **publishable** key in the empty `{url:'',key:''}` part of the `SB` line in `index.html`. Never put a secret or `service_role` key there.

## Safety

- The helper and `stuyou-os.exe` answer only your own computer and only the Stuyou OS page. They can list and open files, but they cannot change or delete them.
- `stuyou-os.exe` can replace only itself, and only with an update that Stuyou signed.
- The lock screen is part of the demo. It is not real protection.
- Only install `.ipoexe` programs from people you trust.

## Licence

Copyright (C) 2026 Stuyou

Stuyou OS is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License as published by the Free Software Foundation, either version 3 of the License, or (at your option) any later version. It comes with no warranty. See [LICENSE](LICENSE).

The Stuyou name and logo are not covered by this licence. If you share your own version, please give it a different name and logo.

## Android app

The `android/` folder is a small Android app that carries `index.html` inside it, so it opens without internet.
It needs Android 8 or newer. GitHub builds it (`.github/workflows/android.yml`) when the `android` branch changes.
To build it yourself, set `ANDROID_HOME` to your Android SDK and run `bash android/build.sh`, then sign
`android/out/unsigned.apk` with your own key. The Stuyou signing key is private and is not in this repository.
