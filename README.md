<div align="center">

<img src="build/appicon.png" width="128" alt="ModBeak"/>

# ModBeak

Modbus scanner and simulator for Windows, macOS and Linux.

[![Release](https://img.shields.io/github/v/release/ka1hung/modbeak?include_prereleases&sort=semver)](https://github.com/ka1hung/modbeak/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

</div>

ModBeak reads and writes PLCs, drives, I/O modules and meters over Modbus TCP and RTU, and shows every byte on the wire. It can also play the device: start a simulator, edit its values by double-clicking, and test your master without hardware.

![A device and the simulator it reads, side by side](docs/scan-and-simulator.png)

## Features

**Scan**
- Modbus TCP and RTU, several devices at the same time, automatic reconnect
- Function codes 01–06, 15 and 16
- UInt16, Int16, Hex, Binary, UInt32, Int32 and Float32 (BE and LE word order), ASCII, Bool. Changing the format does not read the device again
- Double-click a value to write it, click a coil to toggle it, set single bits of a register

**Simulator**
- Modbus TCP (several clients at once) and RTU
- Coils, discrete inputs, holding and input registers, all editable while running
- Registers can count up or change at random, once per second
- Only the ranges you open exist. Everything else answers with the proper exception

**Both**
- Each range is a window you can move, resize, tile and minimise, for one device or for all together
- **COMM** shows the packets of that range, **ERRORS** what went wrong and when
- Import and export as JSON, dark and light theme

![Values next to the packets they came from](docs/scan-dark.png)

## Install

Download the latest build from the [Releases page](https://github.com/ka1hung/modbeak/releases). The builds are not signed, so the system asks once before the first start.

| System | File | First start |
|---|---|---|
| Windows x64 | `…-windows-x64-setup.exe` or the `.zip` | **More info → Run anyway** |
| macOS Apple Silicon | `…-macos-arm64.zip` | **System Settings → Privacy & Security → Open Anyway** |
| Linux x64 | `…-linux-x64.deb` or the `.tar.gz` | needs GTK 4 and WebKitGTK 6 |

On Linux, serial ports usually need `sudo usermod -aG dialout $USER`, then log out and in.

## Quick start

1. **+ Device**: enter the address, press **Test**, then **Save** and **Connect**
2. **+ Watch**: choose function code, start address and quantity
3. Change **ADDR**, **QTY**, **ID**, **FC** or **FORMAT** right in the window; Enter applies it

To try it without a device, add a **+ Simulator** (127.0.0.1:1502) with a watch and press **Start**, then add a device with the same address. **All devices** shows both next to each other.

Good to know:
- Addresses start at 1. Address 1 is `0` on the wire, the same register manuals call 40001
- `LE` formats swap the two registers (CDAB), not the bytes inside them
- A simulator on 127.0.0.1 is reachable from this computer only. Use 0.0.0.0 to let others connect

## Config files

| System | Folder |
|---|---|
| Windows | `%APPDATA%\com.ka1hung\modbeak` |
| macOS | `~/Library/Application Support/com.ka1hung.modbeak` |
| Linux | `~/.local/share/com.ka1hung.modbeak` (or `modbeak`, if v1 used it) |

Settings are saved automatically to `config.v2.json`. The first start imports the `config.json` of ModBeak v1 and leaves that file as it is.

You can run ModBeak twice, for example one to scan and one to simulate. The second window is titled `#2` and has its own file, `config.v2-2.json`. Set `MODBEAK_CONFIG_DIR` to use another folder.

## Build from source

Needs Go 1.26, Node 22.18 or newer and the [Wails 3](https://v3.wails.io) CLI. Linux also needs `libgtk-4-dev libwebkitgtk-6.0-dev pkg-config`.

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
wails3 dev      # run with live reload
wails3 build    # writes bin/ModBeak
go test ./...
```

| Folder | Content |
|---|---|
| `internal/modbus` | TCP and RTU framing, client, serial ports |
| `internal/codec` | value formats |
| `internal/scan`, `internal/sim` | polling and writing; simulator |
| `internal/store` | config files |
| `internal/app` | what the window can call |
| `frontend/` | React user interface |

Pushing a `v*` tag builds all three systems and publishes a release; a tag with a suffix such as `v2.0.0-beta.1` becomes a pre-release.

ModBeak v1, written in Flutter, lives on the [`v1`](https://github.com/ka1hung/modbeak/tree/v1) branch.

## License

[MIT](LICENSE) © 2026 kaihung. Third-party licenses are in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).
