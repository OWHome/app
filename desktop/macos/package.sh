#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
work="$PWD/.local-build"
source_dir="$PWD/desktop/macos"
version=$(node -p 'require("./package.json").version')
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
account=io.github.perchikkirill.openwrthome
key=$(cat "$source_dir/update-public-key.txt")
mkdir -p "$work" release
stage=$(mktemp -d "$work/package.XXXXXXXX")
mkdir -p "$stage/sparkle" "$stage/Home.iconset"
bash "$source_dir/sparkle.sh" "$stage/sparkle"
sparkle="$stage/sparkle"
bundle="$stage/image/OWHome.app"
contents="$bundle/Contents"
mkdir -p "$contents/MacOS" "$contents/Resources/Web" "$contents/Frameworks"
pnpm typecheck
pnpm exec vite build --base ./
node desktop/macos/web.mjs "$contents/Resources/Web"
cp src/pages/about/links.json "$contents/Resources/"
cp "$source_dir/Info.plist" "$contents/"
for field in CFBundleVersion CFBundleShortVersionString; do
  plutil -insert "$field" -string "$version" "$contents/Info.plist"
done
plutil -insert SUPublicEDKey -string "$key" "$contents/Info.plist"
plutil -lint "$contents/Info.plist"
swift "$source_dir/icon.swift" "$stage/Home.iconset"
iconutil -c icns "$stage/Home.iconset" -o "$contents/Resources/Home.icns"
cp LICENSE BRANDING.md "$contents/Resources/"
cp "$sparkle/LICENSE" "$contents/Resources/Sparkle-LICENSE.txt"
ditto --noextattr --norsrc "$sparkle/Sparkle.framework" "$contents/Frameworks/Sparkle.framework"
bash tools/build-host.sh "$contents/MacOS/RouterHost" "$PWD/dist"
codesign --force --sign - "$contents/MacOS/RouterHost"
swiftc -swift-version 5 -target arm64-apple-macosx14.0 -O -F "$sparkle" -framework Sparkle \
  -Xlinker -rpath -Xlinker @executable_path/../Frameworks \
  "$source_dir/main.swift" "$source_dir/Updates.swift" "$source_dir/RouterLogin.swift" "$source_dir/Service.swift" "$source_dir/Services.swift" "$source_dir/RouterBridge.swift" -o "$contents/MacOS/OpenWrtHome"
codesign --force --sign - "$bundle"
codesign --verify --deep --strict --verbose=2 "$bundle"
ln -s /Applications "$stage/image/Applications"
name="OpenWrt-Home-$version-arm64.dmg"
if [[ "${LOCAL_PREVIEW:-}" == 1 ]]; then name="OpenWrt-Home-preview-arm64.dmg"; fi
hdiutil create -quiet -volname 'OWHome' -srcfolder "$stage/image" -format UDZO -fs HFS+ "$stage/$name"
hdiutil verify -quiet "$stage/$name"
if [[ "${GITHUB_ACTIONS:-}" == true || "${LOCAL_PREVIEW:-}" == 1 ]]; then
  echo "Build only. Release signing skipped."
elif [[ $("$sparkle/bin/generate_keys" --account "$account" -p 2>/dev/null || true) == "$key" ]]; then
  "$sparkle/bin/sign_update" --account "$account" -p "$stage/$name" > "$stage/$name.sig"
  swift "$source_dir/verify.swift" "$source_dir/update-public-key.txt" "$stage/$name"
  cp "$stage/$name.sig" "release/$name.sig"
else
  echo "No matching Sparkle key. Local build only, no release signature."
  if [[ -e "release/$name.sig" ]]; then mv "release/$name.sig" "$stage/previous.sig"; fi
fi
cp "$stage/$name" "release/$name"
(cd release && shasum -a 256 "$name" > "$name.sha256")
echo "$PWD/release/$name"
