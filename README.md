# img2iterm

img2iterm generates a terminal color scheme from an image. It extracts the dominant colors of the image, builds a complete 16-color ANSI palette (plus background, foreground, and cursor), and can either apply it to the current terminal immediately or export it as an `.itermcolors` file for import into iTerm2.

## Table of Contents

- [Features](#features)
- [Requirements](#requirements)
- [Installation](#installation)
- [Usage](#usage)
- [Options](#options)
- [Examples](#examples)
- [Restoring Colors on Shell Startup](#restoring-colors-on-shell-startup)
- [Importing into iTerm2](#importing-into-iterm2)
- [How It Works](#how-it-works)
- [Terminal Compatibility](#terminal-compatibility)
- [Troubleshooting](#troubleshooting)
- [License](#license)

## Features

- Supports JPEG, PNG, and HEIC images.
- Dominant color extraction using k-means clustering.
- Generates all 16 ANSI colors (normal and bright), plus background, foreground, cursor, and selection colors.
- Applies the palette instantly to the current terminal session using standard escape sequences.
- Exports to the `.itermcolors` format (iTerm2 property list).
- Detects the current macOS wallpaper automatically when no image is given.
- Single binary with no runtime system dependencies.

## Requirements

- [Go](https://go.dev/dl/) 1.26.1 or later (build only).
- A terminal that supports OSC 4, 10, 11, and 12 escape sequences to apply colors directly (see [Terminal Compatibility](#terminal-compatibility)).
- iTerm2, if you want to import the generated `.itermcolors` file.

## Installation

### Using `go install` (recommended)

```sh
go install github.com/VictorHumberto01/img2iterm@latest
```

The binary is installed to `$(go env GOPATH)/bin` (by default, `~/go/bin`). Make sure that directory is in your `PATH`:

```sh
export PATH="$PATH:$(go env GOPATH)/bin"
```

Add this line to your `~/.zshrc` or `~/.bashrc` to make it permanent.

### Building from source

```sh
git clone https://github.com/VictorHumberto01/img2iterm.git
cd img2iterm
go build -o img2iterm .
```

This creates the `img2iterm` binary in the current directory. To run it from anywhere, move it to a directory in your `PATH`:

```sh
sudo mv img2iterm /usr/local/bin/
```

Alternatively, run `go install .` from the repository directory to install it to `$(go env GOPATH)/bin`.

### Uninstalling

Remove the binary from wherever it was installed:

```sh
rm "$(go env GOPATH)/bin/img2iterm"   # if installed with go install
sudo rm /usr/local/bin/img2iterm      # if moved to /usr/local/bin
```

### Verifying the installation

```sh
img2iterm -h
```

This prints the available flags and their defaults.

## Usage

```sh
img2iterm [-i <image_path>] [-o <output_name>] [-d <0-180>] [-a=false]
```

On macOS, running `img2iterm` with no arguments generates the palette from the current wallpaper. See [Using the current wallpaper](#using-the-current-wallpaper-macos).

By default, img2iterm applies the generated palette to the current terminal. Colors applied this way last only for the current session and are discarded when the window or tab is closed. To keep a scheme permanently, either [restore it from your shell startup file](#restoring-colors-on-shell-startup) or export it as `.itermcolors` and import it into iTerm2.

## Options

| Flag | Type   | Default | Description |
|------|--------|---------|-------------|
| `-i` | string | (none)  | Path to the input image. If omitted, the current wallpaper is used (macOS only). |
| `-o` | string | (none)  | Output file name, without extension. The `.itermcolors` extension is appended automatically. |
| `-d` | number | `90`    | Maximum number of degrees each ANSI color may deviate from its standard hue toward the image's hues, from `0` to `180`. See [Fidelity vs. distinct colors](#fidelity-vs-distinct-colors). |
| `-a` | bool   | `true`  | Apply the colors to the current terminal. Use `-a=false` to disable. |

Behavior for each combination of flags:

| Command | Applies to terminal | Writes `.itermcolors` |
|---------|---------------------|-----------------------|
| `img2iterm` | Yes, and saves the palette for [shell startup](#restoring-colors-on-shell-startup) | No |
| `img2iterm -i photo.jpg` | Yes | No |
| `img2iterm -i photo.jpg -o theme` | Yes | Yes (`theme.itermcolors`) |
| `img2iterm -i photo.jpg -a=false` | No | Yes (`photo.itermcolors`) |
| `img2iterm -i photo.jpg -o theme -a=false` | No | Yes (`theme.itermcolors`) |

When `-a=false` is used without `-o`, the output file name is derived from the image file name.

Note: because `-a` is a boolean flag parsed by Go's `flag` package, the form `-a false` (with a space) does not disable it. Always use `-a=false`.

### Fidelity vs. distinct colors

A terminal palette needs six distinguishable colors (red, green, yellow, blue, magenta, and cyan), but many images contain only one or two hues. Each ANSI color moves toward the closest hue in the image, and the `-d` flag limits how far it may move from its standard hue:

| Value | Result |
|-------|--------|
| `0` | Every color uses its standard hue. Only the background, foreground, and saturation follow the image. |
| `30` | Colors keep their usual identity (red looks red) and pick up a tint from the image. |
| `90` (default) | Colors follow the image: on a purple and orange wallpaper, the palette becomes pinks, oranges, and purples. "Red" may turn pink or orange, and "green" may turn teal. |
| `180` | No limit; colors follow the image as closely as distinguishability allows. |

Regardless of `-d`, the six colors always stay distinguishable: they keep their usual order around the color wheel and at least a minimum perceptual distance from each other. When two neighboring colors end up with similar hues, one is made slightly lighter than the other. Muted palettes get more hue spacing, since muted colors are harder to tell apart.

### Using the current wallpaper (macOS)

When `-i` is omitted, img2iterm asks macOS for the desktop picture of the main display and uses it as the input image:

```sh
img2iterm
```

In this mode, besides applying the colors, img2iterm also writes them to `~/.config/img2iterm/colors`, the file read by the [shell startup snippet](#2-replay-it-on-startup). After changing your wallpaper, run `img2iterm` once and every new terminal will use the matching palette.

The result is cached in `~/.config/img2iterm/cache`. If neither the wallpaper file nor the flags changed since the last run, img2iterm reapplies the saved palette without analyzing the image again, which takes about 20 ms. This makes it cheap enough to call directly from your shell startup file, so the palette follows wallpaper changes automatically:

```zsh
# ~/.zshrc: apply colors from the current wallpaper
[[ -o interactive ]] && img2iterm
```

All other flags work as usual. For example, `img2iterm -d 30` keeps the usual color identities, and `img2iterm -a=false` only writes an `.itermcolors` file named after the wallpaper.

The wallpaper is detected through the `NSWorkspace` API, so no Automation or other permission is required. Notes:

- With multiple displays, the wallpaper of the main display (the one with the menu bar) is used.
- The wallpaper must be an image file in a supported format (JPEG, PNG, or HEIC). Dynamic wallpapers that ship with macOS are HEIC files and work; Aerial wallpapers and solid colors may not.
- If the wallpaper is stored in iCloud Drive and has been offloaded from the Mac, macOS must download it before it can be read.

## Examples

Apply the colors of a wallpaper to the current terminal:

```sh
img2iterm -i ~/Pictures/wallpaper.png
```

Apply the colors and also save the scheme as `ocean.itermcolors`:

```sh
img2iterm -i ~/Pictures/beach.jpg -o ocean
```

Keep the usual color identities (red stays red), with only a tint from the image:

```sh
img2iterm -i ~/Pictures/wallpaper.png -d 30
```

Only generate the file, without changing the terminal:

```sh
img2iterm -i ~/Pictures/IMG_0421.heic -a=false
# Saved to IMG_0421.itermcolors
```

The file is saved to the current working directory. To save it elsewhere, include a path in `-o`:

```sh
img2iterm -i photo.jpg -o ~/themes/photo -a=false
```

## Restoring Colors on Shell Startup

Colors applied with img2iterm last only for the current session. To have them restored every time you open a terminal, save the escape sequences to a file once and replay that file from your shell startup file. This works in any [compatible terminal](#terminal-compatibility), not just iTerm2.

Replaying a saved file is preferable to running `img2iterm -i <image>` on every startup: it is instant, and it always restores the same palette, since color extraction can produce slightly different results on each run. On macOS, running `img2iterm` without `-i` is also fine, because it reuses a cached palette until the wallpaper changes (see [Using the current wallpaper](#using-the-current-wallpaper-macos)).

### 1. Save the palette

On macOS, to use the current wallpaper, simply run:

```sh
img2iterm
```

This applies the colors and saves them to `~/.config/img2iterm/colors` automatically.

To use any other image, redirect the output instead. When run without `-o`, img2iterm writes only the color escape sequences to standard output, so they can be redirected to a file:

```sh
mkdir -p ~/.config/img2iterm
img2iterm -i ~/Pictures/wallpaper.png > ~/.config/img2iterm/colors
```

Do not pass `-o` or `-a=false` here: `-o` adds a `Saved to ...` line to the output, and `-a=false` produces no escape sequences at all.

### 2. Replay it on startup

For zsh, add the following to the end of `~/.zshrc`:

```zsh
# Restore img2iterm terminal colors
if [[ -o interactive && -r ~/.config/img2iterm/colors ]]; then
  cat ~/.config/img2iterm/colors
fi
```

For bash, add the following to the end of `~/.bashrc`:

```bash
# Restore img2iterm terminal colors
if [[ $- == *i* && -r ~/.config/img2iterm/colors ]]; then
  cat ~/.config/img2iterm/colors
fi
```

The interactive-shell check prevents the escape sequences from being written into non-interactive contexts such as `scp`, `rsync`, or scripts. On macOS, Terminal.app and iTerm2 start bash as a login shell, which reads `~/.bash_profile` instead of `~/.bashrc`. If your `~/.bash_profile` does not already load `~/.bashrc`, add this line to it:

```bash
[[ -r ~/.bashrc ]] && source ~/.bashrc
```

Open a new terminal window or run `source ~/.zshrc` (or `source ~/.bashrc`) to apply the change.

### Changing or removing the palette

To switch to a different image, run step 1 again with the new image; after changing your macOS wallpaper, just run `img2iterm`. The next terminal you open will use the new palette.

To stop restoring colors, delete the saved file or remove the block from your startup file:

```sh
rm ~/.config/img2iterm/colors
```

## Importing into iTerm2

1. Generate the `.itermcolors` file using `-o` or `-a=false`.
2. Open iTerm2 and go to **Settings > Profiles > Colors**.
3. Click **Color Presets...** and select **Import...**.
4. Choose the generated `.itermcolors` file.
5. Open **Color Presets...** again and select the imported scheme.

Alternatively, opening the file directly also imports it:

```sh
open theme.itermcolors
```

## How It Works

1. **Load and resize.** The image is downscaled to about 100 pixels, which speeds up analysis without meaningful loss of color information. On macOS, the native ImageIO framework decodes it directly at that size, converting it to sRGB; elsewhere, or if ImageIO fails, it is decoded at full size with Go's decoders and resized with a Lanczos3 filter.
2. **Color extraction.** k-means clustering identifies the 12 dominant colors in the image and how much of it each one covers. All pixels are considered, including very dark and very light ones, so dark wallpapers are represented correctly.
3. **Perceptual color space.** All further work happens in OKLCH, where equal lightness looks equally bright for every hue. This is what keeps blue as readable as yellow on the same background.
4. **Background and foreground.** The background is the darkest color that covers at least 3% of the image, set to a perceptual lightness between 13% and 20% with only a faint tint. The foreground is the lightest color, nearly white with a faint tint.
5. **Neutral tones.** Black (0) is slightly lighter than the background; white (7) and bright white (15) use the foreground tint; bright black (8), commonly used for comments, is made light enough to reach a 3:1 contrast ratio against the background.
6. **Saturation.** img2iterm measures how vivid the image is, comparing each color's chroma with the most it could have at its lightness and hue, and giving more weight to vivid colors so small bright accents still count. This sets the saturation of the whole palette within a fixed range: muted images produce muted but readable palettes, vivid images produce vivid palettes that never turn neon.
7. **Chromatic colors.** Each ANSI color starts at its standard hue (red, yellow, green, cyan, blue, magenta) and moves toward the closest hue found in the image, by at most `-d` degrees (90 by default).
8. **Distinguishability.** The hues are then adjusted as little as possible so they keep their standard order around the color wheel with a minimum spacing, and neighboring colors alternate slightly in lightness when their hues are close. Together this guarantees a minimum perceptual (OKLab) distance between every pair. The spacing grows as saturation drops, because muted colors need more hue difference to tell apart.
9. **Lightness and contrast.** Normal colors (1 to 6) share nearly the same perceptual lightness and bright colors (9 to 14) are lighter; both are guaranteed a contrast ratio of at least 4.5:1 against the background.
10. **Output.** The palette is applied to the terminal via escape sequences and/or written as a property list in `.itermcolors` format. In the exported file, the cursor uses the foreground color, and the selection swaps background and foreground.

Because the background, foreground, and the tint of every color are derived from actual colors in the image, the result preserves the visual identity of the source while keeping each ANSI color recognizable and readable.

## Terminal Compatibility

Applying colors directly uses the OSC 4 (ANSI palette), OSC 10 (foreground), OSC 11 (background), and OSC 12 (cursor) escape sequences. These are supported by most modern terminal emulators, including:

- iTerm2
- kitty
- WezTerm
- Alacritty
- GNOME Terminal and other VTE-based terminals
- Konsole

Support in macOS Terminal.app is limited. In that case, or in any terminal without support, use `-a=false` to generate the file only.

Inside tmux or GNU screen, the escape sequences may be intercepted by the multiplexer and never reach the terminal. Run the command outside the multiplexer, or enable passthrough (for example, `set -g allow-passthrough on` in tmux).

## Troubleshooting

**`Error decoding image: image: unknown format`**
The image format is not supported. Convert it to JPEG, PNG, or HEIC.

**`Error opening image: ... no such file or directory`**
Check the path passed to `-i`. Paths containing spaces must be quoted.

**The terminal colors did not change**
The terminal most likely does not support the OSC sequences used, or the command is running inside a multiplexer. See [Terminal Compatibility](#terminal-compatibility).

**No `.itermcolors` file was created**
With the default options, no file is written. Pass `-o <name>` or use `-a=false`.

**Restoring the original terminal colors**
Applied colors only last for the current session. Open a new tab or window, or run `reset` (results vary by terminal). If the colors come back in every new terminal, they are being restored from your shell startup file; see [Changing or removing the palette](#changing-or-removing-the-palette).

## License

This project is licensed under the GNU General Public License v2.0. See the [LICENSE](LICENSE) file for details.
