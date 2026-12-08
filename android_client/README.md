# Fynescope Android Client (`android_client`)

An Android client for the headless `fynescope-server` (`cmd/fynescope-server`), adapted for small landscape screens with vertically scrollable control tabs.

## UI Adaptations for Small Screens
- **Landscape Orientation**: Locked to landscape mode in `AndroidManifest.xml` (`android:screenOrientation="landscape"`).
- **Vertically Scrollable Control Tabs**: All oscilloscope control tabs (`f(t)`, `f(v)`, `FFT`, `f(f)`, `RLC`, `digital`, `gen`, `extgen`, `digGen`, `vch`, `decode`, `filter`, `corr`, `multiscope`) are wrapped in vertical scroll containers so all channel, timebase, trigger, generator, and analysis controls are accessible on compact screens.
- **Compact Mobile Toolbar & Server Reconnection**:
  - Top toolbar is horizontally scrollable (`container.NewHScroll`) and hides desktop-only window buttons (Fullscreen/Restore/Undock).
  - Includes a **Server** button (`HomeIcon`) to disconnect cleanly and return to the Server Connection screen at any time.
- **Touch Support**:
  - Touch-dragging waveforms, channel offset labels, and trigger markers works directly on the oscilloscope display.
  - Tapping the upper or lower half of a digit on 7-segment displays (`disp7`) increments or decrements that digit on mobile devices.

## Building an Android APK

From `android_client/` (targeting 64-bit ARM Android devices, then page-aligning and signing with APK Signature Scheme v2/v3 so Android's package installer can verify it without stalling):

```bash
cd android_client
ANDROID_HOME=$HOME/Android/Sdk ANDROID_NDK_HOME=$HOME/android-ndk-r25c \
  fyne package -os android/arm64 -app-id com.github.laszlofeher.fynescope.android -icon ../Icon.png

$HOME/Android/Sdk/build-tools/34.0.0/zipalign -f -p 4 Fynescope.apk Fynescope-aligned.apk
$HOME/Android/Sdk/build-tools/34.0.0/apksigner sign \
  --ks ~/.android/debug.keystore --ks-pass pass:android \
  --out Fynescope.apk Fynescope-aligned.apk
rm -f Fynescope-aligned.apk Fynescope.apk.idsig
```

*(Use `-os android` instead of `-os android/arm64` only if you need a universal APK containing `arm64-v8a`, `armeabi-v7a`, `x86`, and `x86_64`.)*

This generates `Fynescope.apk` in the `android_client/` directory.

## Installing `Fynescope.apk`

### Option 1: Install via `adb` (USB or Wireless Debugging / Emulator)

1. Enable **Developer options** and **USB debugging** (or **Wireless debugging**) on your Android phone/tablet, or start an Android Emulator.
2. Verify the device is visible to `adb`:
   ```bash
   adb devices
   ```
3. Install (or upgrade) the APK:
   ```bash
   adb install -r android_client/Fynescope.apk
   ```
   *(Since the debug APK is signed with a debug certificate, click **Install anyway** if Google Play Protect shows an "Unknown app" prompt on the device.)*

To uninstall a previous build if needed:
```bash
adb uninstall com.github.laszlofeher.fynescope.android
```

### Option 2: Direct Install on the Android Device (Sideloading)

1. Copy `Fynescope.apk` into your Android device's local **`Downloads`** folder (do not launch the installer directly from Google Drive or a remote/USB view, as streaming large APKs over a content provider can stall the installer).
2. Open `Fynescope.apk` from **`Downloads`** using the device's system **Files** app.
3. If prompted, allow **Install unknown apps** for the Files app, then tap **Install**.
4. If Google Play Protect prompts **"Unknown app"** (or if `"Installing..."` pauses while Play Protect attempts to scan the debug-signed APK), tap **More details → Install anyway** (or temporarily disable **Scan apps with Play Protect** in **Play Store → Profile → Play Protect → Settings**).

### Connecting to `fynescope-server`

1. Start `fynescope-server` on the host machine connected to the PicoScope (or with `-demo`):
   ```bash
   ./fynescope-server -port 9876
   # or without hardware:
   ./fynescope-server -demo -port 9876
   ```
2. Make sure TCP port `9876` is reachable on your local network (e.g. `sudo ufw allow 9876/tcp` on Linux if a firewall is active).
3. Launch **Fynescope** on Android, enter the server's LAN IP and port (e.g. `192.168.1.10:9876`, or tap **Android Emulator Host (`10.0.2.2:9876`)** when running inside an emulator), and tap **Connect to Server**.

## Running Locally (Desktop Preview of Mobile UI)

1. Start the headless server in demo mode:
   ```bash
   go run ./cmd/fynescope-server -demo -port 9876
   ```
2. Run the Android client UI locally:
   ```bash
   go run ./android_client -addr 127.0.0.1:9876 -connect
   ```

