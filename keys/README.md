# Package signing keys

The `.deb`, `.rpm` and `.apk` packages on each [release](https://github.com/DanielTso/forge/releases)
(from v0.11.0) are signed. These are the public halves of the keys:

| File | Signs | Fingerprint |
|---|---|---|
| `forge-packages.asc` | `.rpm` and `.deb` (OpenPGP, RSA 4096, expires 2031-12-04) | `5F7C 0310 04F4 46C4 F734  0487 EE3C CBDE 5B8C 423E` |
| `forge-packages.rsa.pub` | `.apk` (RSA 4096) | n/a: Alpine trusts the key file itself |

**Fedora, RHEL, openSUSE:**

```sh
sudo rpm --import https://raw.githubusercontent.com/DanielTso/forge/main/keys/forge-packages.asc
rpm -K forge_linux_amd64.rpm   # "digests signatures OK"
```

**Alpine** (as root): put the key where `apk` looks for trusted keys, then install without `--allow-untrusted`:

```sh
wget -O /etc/apk/keys/forge-packages.rsa.pub \
  https://raw.githubusercontent.com/DanielTso/forge/main/keys/forge-packages.rsa.pub
apk add forge_linux_amd64.apk
```

**Debian, Ubuntu:** `dpkg` does not check package signatures, so rely on the `checksums.txt` check in the
README's install recipe.

The private keys live only in this repository's GitHub Actions secrets (`NFPM_GPG_KEY`, `NFPM_APK_KEY`), which
the release workflow writes to temporary files for GoReleaser.
