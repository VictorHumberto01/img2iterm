# img2iterm

img2iterm keeps iTerm2 colored after your macOS wallpaper. It builds a 16-color palette from the wallpaper and writes it as an iTerm2 profile, **img2iterm Wallpaper**, then keeps that profile up to date while iTerm2 is open. When you change the wallpaper, open sessions change colors in place. There is nothing to add to your shell startup file, and nothing runs while iTerm2 is closed.

img2iterm is the small, iTerm2-only tool. For the same palette in other apps (VS Code, Zed, Neovim), see [matiz](https://github.com/VictorHumberto01/matiz) and [matiz-themes](https://github.com/VictorHumberto01/matiz-themes).

## Table of Contents

- [Requirements](#requirements)
- [Installation](#installation)
- [Usage](#usage)
- [How It Works](#how-it-works)
- [Troubleshooting](#troubleshooting)
- [Uninstalling](#uninstalling)
- [License](#license)

## Requirements

- macOS and [iTerm2](https://iterm2.com).
- [Go](https://go.dev/dl/) 1.26.1 or later, to build img2iterm (`brew install go`).
- iTerm2's Python runtime, which iTerm2 uses to run AutoLaunch scripts. If it is not installed, use **Scripts → Manage → Install Python Runtime** in iTerm2.

## Installation

```sh
git clone https://github.com/VictorHumberto01/img2iterm.git
cd img2iterm
./install.sh
```

The script:

1. Builds img2iterm and installs it to `$(go env GOPATH)/bin` (by default, `~/go/bin`).
2. Writes the **img2iterm Wallpaper** profile from your current wallpaper.
3. Installs `img2iterm.py` in iTerm2's AutoLaunch folder, so img2iterm starts with iTerm2.

Then, in iTerm2:

1. Go to **Settings → Profiles**, select **img2iterm Wallpaper**, and choose **Other Actions… → Set as Default**.
2. Start the script with **Scripts → AutoLaunch → img2iterm.py**, or restart iTerm2.

If you used an older version of img2iterm, remove its lines from your shell startup file (such as `img2iterm` or `cat ~/.config/img2iterm/colors`). Escape sequences set colors per session and would override the profile. The installer lists any such lines it finds in `~/.zshrc`, `~/.bashrc` and `~/.bash_profile`.

To update, pull the repository and run `./install.sh` again, then restart the script from **Scripts → AutoLaunch**.

## Usage

Once installed, there is nothing to run: change the wallpaper and the colors follow.

| Command | Description |
|---------|-------------|
| `img2iterm` | Writes the profile from the current wallpaper. |
| `img2iterm -i <image>` | Writes the profile from an image instead. The AutoLaunch script replaces it with the wallpaper's colors the next time the wallpaper changes or iTerm2 starts. |
| `img2iterm -d <0-180>` | Sets how far each color may move from its standard hue toward the image's hues (90 by default). See below. |
| `img2iterm -watch` | Keeps the profile in sync with the wallpaper until iTerm2 quits. This is what the AutoLaunch script runs. |

To always use a different `-d`, install with it: `./install.sh -d 30`.

### Fidelity vs. distinct colors

A terminal palette needs six distinguishable colors (red, green, yellow, blue, magenta, and cyan), but many images contain only one or two hues. Each ANSI color moves toward the closest hue in the image, and `-d` limits how far it may move from its standard hue:

| Value | Result |
|-------|--------|
| `0` | Every color uses its standard hue. Only the background, foreground, and saturation follow the image. |
| `30` | Colors keep their usual identity (red looks red) and pick up a tint from the image. |
| `90` (default) | Colors follow the image: on a purple and orange wallpaper, the palette becomes pinks, oranges, and purples. "Red" may turn pink or orange, and "green" may turn teal. |
| `180` | No limit; colors follow the image as closely as distinguishability allows. |

Regardless of `-d`, the six colors always stay distinguishable: they keep their usual order around the color wheel and at least a minimum perceptual distance from each other.

## How It Works

### Keeping the profile in sync

- **Dynamic profile.** The colors are written to `~/Library/Application Support/iTerm2/DynamicProfiles/img2iterm.json`. iTerm2 reloads files in that folder as soon as they change, so sessions using the profile update in place. The profile only sets colors; everything else (font, keys, window) comes from the profile named `Default`, or from your default profile if there is none with that name.
- **AutoLaunch.** iTerm2 runs `Scripts/AutoLaunch/img2iterm.py` when it starts; the script starts `img2iterm -watch`. img2iterm writes the profile right away, in case the wallpaper changed while iTerm2 was closed, then waits on kqueue for two events: a change in the folder where macOS records the wallpaper, and iTerm2 exiting. Waiting uses no CPU. When iTerm2 quits, img2iterm exits.
- **Cache.** The generated profile is cached in `~/.config/img2iterm/cache`, keyed by the wallpaper file and `-d`. If neither changed, img2iterm reuses it instead of analyzing the image again (about 30 ms instead of about 0.6 s), and the profile file is only rewritten when its contents change.

### The palette

1. **Load and resize.** The image is downscaled to about 100 pixels with macOS's ImageIO, converting it to sRGB. If ImageIO fails, it is decoded with Go's decoders (JPEG, PNG and HEIC) and resized with a Lanczos3 filter.
2. **Color extraction.** k-means clustering identifies the 12 dominant colors in the image and how much of it each one covers. All pixels are considered, including very dark and very light ones, so dark wallpapers are represented correctly.
3. **Perceptual color space.** All further work happens in OKLCH, where equal lightness looks equally bright for every hue. This is what keeps blue as readable as yellow on the same background.
4. **Background and foreground.** The background is the darkest color that covers at least 3% of the image, set to a perceptual lightness between 13% and 20% with only a faint tint. The foreground is the lightest color, nearly white with a faint tint.
5. **Neutral tones.** Black (0) is slightly lighter than the background; white (7) and bright white (15) use the foreground tint; bright black (8), commonly used for comments, is made light enough to reach a 3:1 contrast ratio against the background.
6. **Saturation.** img2iterm measures how vivid the image is and sets the saturation of the whole palette within a fixed range: muted images produce muted but readable palettes, vivid images produce vivid palettes that never turn neon.
7. **Chromatic colors.** Each ANSI color starts at its standard hue and moves toward the closest hue found in the image, by at most `-d` degrees.
8. **Distinguishability.** The hues are adjusted as little as possible so they keep their standard order around the color wheel with a minimum spacing, and neighboring colors alternate slightly in lightness when their hues are close. This guarantees a minimum perceptual (OKLab) distance between every pair.
9. **Lightness and contrast.** Normal colors (1 to 6) share nearly the same perceptual lightness and bright colors (9 to 14) are lighter; both reach a contrast ratio of at least 4.5:1 against the background.
10. **Profile.** The cursor uses the foreground color, the selection is a blend of the background and blue, and links are blue.

The profile turns off **Use separate colors for light and dark mode**, which the parent profile may have on, since its light and dark colors would take precedence over the generated ones.

## Troubleshooting

**The colors do not change when I change the wallpaper**
Check that **img2iterm Wallpaper** is the profile of the session, and that the script is running: it appears with a check mark in **Scripts → AutoLaunch**. Errors appear in **Scripts → Manage → Console**.

**A session keeps old colors**
Colors set by escape sequences, for example from a shell startup file, override the profile for that session. Remove them and open a new session.

**`detecting wallpaper` errors**
The wallpaper must be an image file (JPEG, PNG or HEIC). Dynamic wallpapers that ship with macOS are HEIC files and work; Aerial wallpapers and solid colors may not. With several displays, the main display's wallpaper is used.

## Uninstalling

```sh
./install.sh --uninstall
```

This stops img2iterm and removes the binary, the AutoLaunch script, the profile and the cache. If **img2iterm Wallpaper** was your default profile, choose another one in **Settings → Profiles**.

## License

This project is licensed under the GNU General Public License v2.0. See the [LICENSE](LICENSE) file for details.
