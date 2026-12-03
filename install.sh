#!/bin/sh
# kCaddy2 installer: install / upgrade / uninstall kcaddy on Linux.
#
#   curl -fsSL https://raw.githubusercontent.com/3a9f6a8896/kCaddy2/main/install.sh | sh
#   sh install.sh [--yes] [--dir DIR] [--mode binary|source] [--version V] ...
#
# POSIX sh. Everything lives in functions; `main "$@"` is the last line so a
# truncated download executes nothing. Secrets are never printed or put in argv.
# Release asset contract: docs/technical/release.md (kcaddy_<V>_linux_<arch>.tar.gz,
# checksums.txt, webui-dist_<V>.tar.gz; V = tag without leading "v").

set -eu

GO_MODULE="github.com/3a9f6a8896/kcaddy2"
DEFAULT_REPO="3a9f6a8896/kCaddy2"
DEFAULT_DIR="/opt/kcaddy"
# Best-effort floor for the glibc the release binaries are built against.
MIN_GLIBC="${KCADDY_MIN_GLIBC:-2.35}"

TMP_DIRS=""

say() { printf '%s\n' "$*"; }
note() { printf 'note: %s\n' "$*" >&2; }
warn() { printf 'warning: %s\n' "$*" >&2; }
die() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}

cleanup() {
  for d in $TMP_DIRS; do
    [ -n "$d" ] && [ -d "$d" ] && rm -rf "$d"
  done
  return 0
}

mk_tmp() {
  mktemp -d "${TMPDIR:-/tmp}/kcaddy-install.XXXXXXXX"
}

usage() {
  cat <<'EOF'
kCaddy2 installer

Usage: install.sh [options]

  --yes                 non-interactive; accept defaults (KCADDY_YES=1)
  --dir DIR             install root, absolute (KCADDY_DIR, default /opt/kcaddy)
  --mode binary|source  install a release binary or build from source (KCADDY_MODE)
  --version V           release version/tag (KCADDY_VERSION, default latest)
  --service             install and start the systemd unit (KCADDY_SERVICE=1)
  --no-service          do not install a systemd unit (KCADDY_SERVICE=0)
  --no-symlink          do not create the /usr/local/bin/kcaddy symlink
  --host HOST           GitHub host, e.g. a GHE host (KCADDY_HOST, default github.com)
  --repo OWNER/NAME     repository (KCADDY_REPO, default 3a9f6a8896/kCaddy2)
  --uninstall           remove kcaddy (asks before touching config/data)
  --help                this text

Environment: GITHUB_TOKEN (private repos; sent only to the selected host over
https, via curl config on stdin). KCADDY_PORT (readiness poll, default 7770).
Layout: DIR/{bin,config,data,logs}. Existing config/.env values are never changed.
EOF
}

# ---------------------------------------------------------------- prompting

have_tty() {
  [ -r /dev/tty ] && [ -w /dev/tty ] && (: </dev/tty) 2>/dev/null
}

# ask PROMPT DEFAULT -> sets REPLY
ask() {
  if [ "$YES" = 1 ]; then
    REPLY="$2"
    return 0
  fi
  if [ -n "$2" ]; then
    printf '%s [%s]: ' "$1" "$2" >/dev/tty
  else
    printf '%s: ' "$1" >/dev/tty
  fi
  REPLY=""
  read -r REPLY </dev/tty || REPLY=""
  [ -n "$REPLY" ] || REPLY="$2"
}

# confirm PROMPT DEFAULT(y|n): returns 0 for yes. --yes answers the default.
confirm() {
  _def="$2"
  if [ "$YES" = 1 ]; then
    [ "$_def" = y ]
    return
  fi
  ask "$1 (y/n)" "$_def"
  case "$REPLY" in
    y | Y | yes | YES | Yes) return 0 ;;
    *) return 1 ;;
  esac
}

# priv CMD...: run with root rights. Interactive sudo may prompt; --yes never prompts.
priv() {
  if [ "$(id -u)" = 0 ]; then
    "$@"
  elif command -v sudo >/dev/null 2>&1; then
    if [ "$YES" = 1 ]; then
      sudo -n "$@"
    else
      sudo "$@"
    fi
  else
    return 1
  fi
}

# ---------------------------------------------------------------- validation

valid_chars() { # valid_chars STRING -> 0 if only [A-Za-z0-9._/-]
  case "$1" in
    "" | *[!A-Za-z0-9._/-]*) return 1 ;;
  esac
  return 0
}

validate_dir() {
  valid_chars "$DIR" || die "--dir contains characters outside [A-Za-z0-9._/-]"
  case "$DIR" in
    /*) ;;
    *) die "--dir must be an absolute path" ;;
  esac
  case "/$DIR/" in
    */../*) die "--dir must not contain '..'" ;;
  esac
  # normalise: collapse repeated and trailing slashes
  DIR=$(printf '%s' "$DIR" | sed 's://*:/:g; s:/$::')
  [ -n "$DIR" ] || die "--dir must not be /"
  case "$DIR" in
    /*/*) ;;
    *) die "--dir must be at least two levels deep (e.g. /opt/kcaddy)" ;;
  esac
}

validate_repo() {
  valid_chars "$REPO" || die "--repo contains characters outside [A-Za-z0-9._/-]"
  case "$REPO" in
    */*/* | /* | */ | *..*) die "--repo must look like OWNER/NAME" ;;
    */*) ;;
    *) die "--repo must look like OWNER/NAME" ;;
  esac
}

validate_host() {
  case "$HOST" in
    "" | *[!A-Za-z0-9.:-]*) die "--host contains invalid characters" ;;
  esac
}

validate_version() {
  case "$1" in
    "" | *[!A-Za-z0-9._+-]*) die "invalid version: $1" ;;
  esac
}

# ---------------------------------------------------------------- platform

detect_arch() {
  case "$(uname -m)" in
    x86_64 | amd64) ARCH=amd64 ;;
    aarch64 | arm64) ARCH=arm64 ;;
    *) die "unsupported architecture: $(uname -m) (need x86_64 or aarch64)" ;;
  esac
}

detect_distro() {
  PKG=""
  DISTRO=""
  if [ -r /etc/os-release ]; then
    # shellcheck disable=SC1091
    _ids=$(. /etc/os-release 2>/dev/null && printf '%s %s' "${ID:-}" "${ID_LIKE:-}")
    DISTRO="$_ids"
    case " $_ids " in
      *" debian "* | *" ubuntu "*) PKG=apt ;;
      *" rhel "* | *" fedora "* | *" centos "* | *" rocky "* | *" almalinux "* | *" alma "*)
        if command -v dnf >/dev/null 2>&1; then PKG=dnf; elif command -v yum >/dev/null 2>&1; then PKG=yum; fi
        ;;
    esac
  fi
}

pkg_name() { # pkg_name COMMAND -> package name for $PKG
  case "$1" in
    sha256sum) printf 'coreutils' ;;
    go)
      if [ "$PKG" = apt ]; then printf 'golang-go'; else printf 'golang'; fi
      ;;
    *) printf '%s' "$1" ;;
  esac
}

check_glibc() {
  [ "$MODE" = binary ] || return 0
  command -v ldd >/dev/null 2>&1 || return 0
  _line=$(ldd --version 2>&1 | sed -n 1p || true)
  case "$_line" in *musl*) die "musl libc is not supported (glibc required)" ;; esac
  _gv=$(printf '%s' "$_line" | awk '{print $NF}')
  case "$_gv" in
    [0-9]*.[0-9]*) ;;
    *) return 0 ;;
  esac
  if ! ver_ge "$_gv" "$MIN_GLIBC"; then
    warn "glibc $_gv is older than $MIN_GLIBC; the release binary may fail to start"
  fi
}

# ver_ge A B: numeric dotted compare, returns 0 if A >= B.
ver_ge() {
  awk -v a="$1" -v b="$2" 'BEGIN {
    na = split(a, x, "."); nb = split(b, y, ".")
    n = (na > nb) ? na : nb
    for (i = 1; i <= n; i++) {
      xi = (i <= na) ? x[i] + 0 : 0; yi = (i <= nb) ? y[i] + 0 : 0
      if (xi > yi) exit 0
      if (xi < yi) exit 1
    }
    exit 0 }'
}

check_deps() {
  detect_distro
  _req="tar openssl sha256sum"
  [ "$LOCAL_BASE" = 1 ] || _req="$_req curl"
  [ "$MODE" = source ] && _req="$_req go gcc"
  _missing=""
  for c in $_req caddy; do
    command -v "$c" >/dev/null 2>&1 || _missing="$_missing $c"
  done
  [ -n "$_missing" ] || {
    note "docker is optional (only for 'task docker:*')"
    return 0
  }
  say "Missing dependencies:$_missing"
  _pkgs=""
  for c in $_missing; do _pkgs="$_pkgs $(pkg_name "$c")"; done
  _cmd=""
  case "$PKG" in
    apt) _cmd="sudo apt-get install -y$_pkgs" ;;
    dnf) _cmd="sudo dnf install -y$_pkgs" ;;
    yum) _cmd="sudo yum install -y$_pkgs" ;;
  esac
  if [ -n "$_cmd" ]; then
    say "Install command: $_cmd"
    note "caddy may need an extra repository on your distro; see https://caddyserver.com/docs/install"
    if [ "$YES" != 1 ] && confirm "Run it now with sudo?" n; then
      # shellcheck disable=SC2086
      case "$PKG" in
        apt) priv apt-get install -y $_pkgs || warn "package install failed" ;;
        dnf) priv dnf install -y $_pkgs || warn "package install failed" ;;
        yum) priv yum install -y $_pkgs || warn "package install failed" ;;
      esac
    fi
  else
    say "Unknown distribution (${DISTRO:-unknown}); install:$_missing"
  fi
  for c in $_req; do
    command -v "$c" >/dev/null 2>&1 || die "required dependency missing: $c"
  done
  command -v caddy >/dev/null 2>&1 || warn "caddy is not installed; kcaddy needs it at runtime"
  return 0
}

# ---------------------------------------------------------------- downloads

# http_get URL OUT [ACCEPT]: curl with optional token on stdin config.
http_get() {
  _url="$1"
  _out="$2"
  _accept="${3:-}"
  command -v curl >/dev/null 2>&1 || die "curl is required"
  _tok=0
  if [ -n "${GITHUB_TOKEN:-}" ]; then
    case "$_url" in
      "https://$HOST/"* | "$API_BASE/"*) _tok=1 ;;
    esac
  fi
  _cfg="url = \"$_url\"
output = \"$_out\"
"
  [ -n "$_accept" ] && _cfg="${_cfg}header = \"Accept: $_accept\"
"
  [ "$_tok" = 1 ] && _cfg="${_cfg}header = \"Authorization: Bearer ${GITHUB_TOKEN}\"
"
  # config on stdin: the token never appears in argv; redirects to other hosts
  # drop the Authorization header (no --location-trusted).
  if ! printf '%s' "$_cfg" | curl -fsSL --proto '=https' --tlsv1.2 --retry 2 -K - 2>"$TMP/curl.err"; then
    _code=$(sed -n 's/.*error: \([0-9][0-9]*\).*/\1/p' "$TMP/curl.err" | sed -n 1p)
    case "$_code" in
      401 | 404) [ -n "${GITHUB_TOKEN:-}" ] || note "got HTTP $_code; for private repos set GITHUB_TOKEN" ;;
      403) note "HTTP 403 (rate limited?): set GITHUB_TOKEN or pass --version" ;;
    esac
    die "download failed: $(printf '%s' "$_url" | sed 's/[?#].*//')"
  fi
}

# fetch NAME DEST: fetch one release asset.
fetch() {
  _name="$1"
  _dest="$2"
  if [ -n "${KCADDY_RELEASE_BASE:-}" ]; then
    case "$KCADDY_RELEASE_BASE" in
      file://*) cp "${KCADDY_RELEASE_BASE#file://}/$_name" "$_dest" 2>/dev/null || die "not found in release base: $_name" ;;
      https://*) http_get "${KCADDY_RELEASE_BASE%/}/$_name" "$_dest" ;;
      /*) cp "$KCADDY_RELEASE_BASE/$_name" "$_dest" 2>/dev/null || die "not found in release base: $_name" ;;
      *) die "KCADDY_RELEASE_BASE must be a directory, file:// or https:// URL" ;;
    esac
    return 0
  fi
  if [ -n "${GITHUB_TOKEN:-}" ]; then
    # Private repos: resolve the API asset URL (browser URLs need a session).
    if [ ! -s "$TMP/release.json" ]; then
      http_get "$API_BASE/repos/$REPO/releases/tags/$TAG" "$TMP/release.json" "application/vnd.github+json"
    fi
    # shellcheck disable=SC2020
    _aurl=$(tr ',{}' '\n\n\n' <"$TMP/release.json" | awk -v n="$_name" '
      /"url": *"[^"]*\/releases\/assets\/[0-9]+"/ { u = $0; sub(/^.*"url": *"/, "", u); sub(/".*$/, "", u) }
      $0 ~ "\"name\": *\"" n "\"" { print u; exit }')
    [ -n "$_aurl" ] || die "asset not found in release $TAG: $_name"
    http_get "$_aurl" "$_dest" "application/octet-stream"
    return 0
  fi
  http_get "https://$HOST/$REPO/releases/download/$TAG/$_name" "$_dest"
}

resolve_version() {
  if [ -n "$VERSION" ] && [ "$VERSION" != latest ]; then
    V="${VERSION#v}"
    validate_version "$V"
    TAG="v$V"
    return 0
  fi
  [ -z "${KCADDY_RELEASE_BASE:-}" ] || die "KCADDY_RELEASE_BASE requires --version"
  http_get "$API_BASE/repos/$REPO/releases/latest" "$TMP/latest.json" "application/vnd.github+json"
  TAG=$(sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' "$TMP/latest.json" | sed -n 1p)
  [ -n "$TAG" ] || die "could not resolve the latest release of $REPO"
  V="${TAG#v}"
  validate_version "$V"
}

# verify_asset FILE NAME: sha256sum -c semantics against $TMP/checksums.txt.
verify_asset() {
  _file="$1"
  _name="$2"
  _line=$(awk -v n="$_name" '{ f = $2; sub(/^\*/, "", f); if (f == n) { print; exit } }' "$TMP/checksums.txt")
  [ -n "$_line" ] || die "no checksum line for $_name in checksums.txt; refusing to install"
  _hash=$(printf '%s' "$_line" | awk '{print $1}')
  printf '%s  %s\n' "$_hash" "$_name" >"$TMP/one.sum"
  _bn=$(dirname "$_file")
  if ! (cd "$_bn" && [ "$(basename "$_file")" = "$_name" ] && sha256sum -c "$TMP/one.sum" >/dev/null 2>&1); then
    die "checksum mismatch for $_name; refusing to install"
  fi
}

# ---------------------------------------------------------------- install

make_layout() {
  for d in "$DIR" "$DIR/bin" "$DIR/config" "$DIR/data" "$DIR/logs"; do
    [ -d "$d" ] || mkdir -p "$d" || die "cannot create $d (try a writable --dir, or run with sudo)"
  done
  [ -w "$DIR/bin" ] || die "$DIR/bin is not writable"
  chmod 700 "$DIR/config" "$DIR/data" 2>/dev/null || true
}

# install_binary SRC: atomic replace of DIR/bin/kcaddy, keeping .prev
install_binary() {
  _new="$DIR/bin/.kcaddy.new.$$"
  cp "$1" "$_new" || die "cannot write $_new"
  chmod 755 "$_new"
  if [ -f "$DIR/bin/kcaddy" ]; then
    cp -p "$DIR/bin/kcaddy" "$DIR/bin/kcaddy.prev" || warn "could not keep kcaddy.prev"
  fi
  mv -f "$_new" "$DIR/bin/kcaddy" || die "cannot install $DIR/bin/kcaddy"
}

install_from_binary() {
  _asset="kcaddy_${V}_linux_${ARCH}.tar.gz"
  fetch checksums.txt "$TMP/checksums.txt"
  fetch "$_asset" "$TMP/$_asset"
  verify_asset "$TMP/$_asset" "$_asset"
  mkdir "$TMP/x"
  tar -xzf "$TMP/$_asset" -C "$TMP/x" kcaddy || die "archive does not contain kcaddy"
  [ -f "$TMP/x/kcaddy" ] || die "archive does not contain kcaddy"
  make_layout
  install_binary "$TMP/x/kcaddy"
}

install_from_source() {
  command -v go >/dev/null 2>&1 || die "go is required for --mode source"
  command -v gcc >/dev/null 2>&1 || die "a C compiler (gcc) is required for --mode source"
  _src="source_${V}.tar.gz"
  mkdir "$TMP/src"
  if [ -n "${KCADDY_RELEASE_BASE:-}" ]; then
    fetch "$_src" "$TMP/$_src"
  elif [ -n "${GITHUB_TOKEN:-}" ]; then
    http_get "$API_BASE/repos/$REPO/tarball/$TAG" "$TMP/$_src"
  else
    http_get "https://$HOST/$REPO/archive/refs/tags/$TAG.tar.gz" "$TMP/$_src"
  fi
  tar -xzf "$TMP/$_src" -C "$TMP/src" --strip-components=1 || die "cannot extract source archive"
  [ -f "$TMP/src/go.mod" ] || die "source archive has no go.mod"
  _need=$(awk '$1 == "go" { print $2; exit }' "$TMP/src/go.mod")
  _have=$(go version | sed -n 's/.* go\([0-9][0-9.]*\).*/\1/p')
  [ -n "$_have" ] || die "cannot parse 'go version'"
  ver_ge "$_have" "$_need" || die "go $_have is older than required $_need"
  _spa="webui-dist_${V}.tar.gz"
  fetch checksums.txt "$TMP/checksums.txt"
  fetch "$_spa" "$TMP/$_spa"
  verify_asset "$TMP/$_spa" "$_spa"
  _dist="$TMP/src/app/interfaces/http/webui/dist"
  mkdir -p "$_dist"
  tar -xzf "$TMP/$_spa" -C "$_dist" || die "cannot extract web UI archive"
  _date=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  _pk="$GO_MODULE/app/interfaces/kcaddycli"
  say "Building kcaddy $V from source (this can take a few minutes)..."
  (
    cd "$TMP/src" &&
      GOTOOLCHAIN=local CGO_ENABLED=1 go build -tags duckdb -trimpath \
        -ldflags "-s -w -X $_pk.Version=$V -X $_pk.Commit=source -X $_pk.Date=$_date" \
        -o "$TMP/kcaddy.built" ./cmd/kcaddy
  ) || die "go build failed"
  make_layout
  install_binary "$TMP/kcaddy.built"
}

# ---------------------------------------------------------------- config

env_has() { grep -q "^$1=" "$ENV_FILE" 2>/dev/null; }

env_value_len() { # length of value, never prints it
  awk -F= -v k="$1" '$1 == k { print length(substr($0, length(k) + 2)); exit }' "$ENV_FILE"
}

env_nl_fix() {
  if [ -s "$ENV_FILE" ] && [ -n "$(tail -c1 "$ENV_FILE")" ]; then
    printf '\n' >>"$ENV_FILE"
  fi
}

add_secret_b64() { # add_secret_b64 KEY BYTES MINLEN
  env_has "$1" && return 0
  _t="$DIR/config/.secret.$$"
  (
    umask 077
    { printf '%s=' "$1" && openssl rand -base64 "$2"; } >"$_t"
  ) || {
    rm -f "$_t"
    die "openssl failed generating $1"
  }
  _len=$(awk -F= '{ print length(substr($0, length($1) + 2)) }' "$_t")
  if [ "${_len:-0}" -lt "$3" ]; then
    rm -f "$_t"
    die "generated $1 is too short"
  fi
  env_nl_fix
  cat "$_t" >>"$ENV_FILE"
  rm -f "$_t"
  ADDED="$ADDED $1"
}

add_jwt_key() {
  env_has KCADDY_JWT_PRIVATE_KEY && return 0
  _pem="$DIR/config/.jwt.$$"
  _t="$DIR/config/.secret.$$"
  (
    umask 077
    openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$_pem" 2>/dev/null &&
      {
        printf 'KCADDY_JWT_PRIVATE_KEY="'
        awk 'BEGIN { ORS = "" } { print $0 "\\n" }' "$_pem"
        printf '"\n'
      } >"$_t"
  ) || {
    rm -f "$_pem" "$_t"
    die "openssl failed generating the JWT signing key"
  }
  rm -f "$_pem"
  # single .env line; PEM newlines are stored as \n inside double quotes
  if [ "$(wc -l <"$_t")" -ne 1 ]; then
    rm -f "$_t"
    die "unexpected JWT key encoding"
  fi
  env_nl_fix
  cat "$_t" >>"$ENV_FILE"
  rm -f "$_t"
  ADDED="$ADDED KCADDY_JWT_PRIVATE_KEY"
}

setup_env() {
  ENV_FILE="$DIR/config/.env"
  ADDED=""
  _fresh=0
  if [ ! -e "$ENV_FILE" ]; then
    _fresh=1
    (
      umask 077
      : >"$ENV_FILE"
    ) || die "cannot create $ENV_FILE"
  fi
  chmod 600 "$ENV_FILE" || warn "could not chmod 600 $ENV_FILE"
  add_secret_b64 KCADDY_CRYPTO_KEY 32 32
  add_secret_b64 KCADDY_ADMIN_PASSWORD 24 16
  add_jwt_key
  if [ "$_fresh" = 1 ] && ! env_has DATABASE_URL; then
    ask "PostgreSQL DATABASE_URL (blank = in-memory storage)" ""
    if [ -n "$REPLY" ]; then
      env_nl_fix
      printf 'DATABASE_URL=%s\n' "$REPLY" >>"$ENV_FILE"
      ADDED="$ADDED DATABASE_URL"
    fi
    REPLY=""
  fi
  if ! env_has KCADDY_ENV && env_has KCADDY_CRYPTO_KEY && env_has KCADDY_JWT_PRIVATE_KEY; then
    env_nl_fix
    printf 'KCADDY_ENV=production\n' >>"$ENV_FILE"
    ADDED="$ADDED KCADDY_ENV"
  fi
  chmod 600 "$ENV_FILE"
  if [ -n "$ADDED" ]; then
    say "Added to $ENV_FILE:$ADDED"
  else
    say "$ENV_FILE already complete; no values changed"
  fi
  if [ "$_fresh" = 1 ]; then
    say "The initial admin password is KCADDY_ADMIN_PASSWORD in $ENV_FILE (mode 600)."
    warn "Back up config/.env: losing KCADDY_CRYPTO_KEY makes stored secrets unreadable."
  fi
}

# ---------------------------------------------------------------- symlink / service

link_dir() { printf '%s' "${KCADDY_SYMLINK_DIR:-/usr/local/bin}"; }

setup_symlink() {
  [ "$SYMLINK" = 1 ] || return 0
  _ld=$(link_dir)
  _lk="$_ld/kcaddy"
  if [ -L "$_lk" ] && [ "$(readlink "$_lk")" = "$DIR/bin/kcaddy" ]; then
    return 0
  fi
  if [ -e "$_lk" ] && [ ! -L "$_lk" ]; then
    warn "$_lk exists and is not a symlink; leaving it alone"
    return 0
  fi
  if [ "$(id -u)" = 0 ] || [ -w "$_ld" ]; then
    ln -sf "$DIR/bin/kcaddy" "$_lk" || warn "could not create $_lk"
    return 0
  fi
  if [ "$YES" = 1 ]; then
    note "skipping symlink (needs sudo); run: sudo ln -sf $DIR/bin/kcaddy $_lk"
    return 0
  fi
  if confirm "Create symlink $_lk with sudo?" y; then
    priv ln -sf "$DIR/bin/kcaddy" "$_lk" || warn "could not create $_lk"
  fi
}

render_unit() {
  cat <<EOF
[Unit]
Description=kCaddy2 management server
After=network-online.target
Wants=network-online.target

[Service]
User=$SVC_USER
WorkingDirectory=$DIR
Environment=KCADDY_HOME=$DIR
ExecStart=$DIR/bin/kcaddy mgt serve
Restart=on-failure
RestartSec=3
NoNewPrivileges=true

[Install]
WantedBy=multi-user.target
EOF
}

unit_path() { printf '%s' "${KCADDY_UNIT_PATH:-/etc/systemd/system/kcaddy.service}"; }

setup_service() {
  SERVICE_STARTED=0
  _active=0
  if command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet kcaddy 2>/dev/null; then
    _active=1
  fi
  case "$SERVICE" in
    0) _want=0 ;;
    1) _want=1 ;;
    *)
      _want=0
      if [ "$_active" = 1 ] || [ -f "$(unit_path)" ]; then
        _want=1
      elif [ "$YES" != 1 ] && command -v systemctl >/dev/null 2>&1; then
        confirm "Install and start a systemd service (needs sudo)?" y && _want=1
      fi
      ;;
  esac
  [ "$_want" = 1 ] || {
    [ "$_active" = 1 ] && note "kcaddy service is active but was not restarted (--no-service)"
    return 0
  }
  command -v systemctl >/dev/null 2>&1 || {
    warn "systemctl not found; skipping service"
    return 0
  }
  SVC_USER=$(id -un)
  _u="$TMP/kcaddy.service"
  render_unit >"$_u"
  if ! priv install -m 644 "$_u" "$(unit_path)"; then
    warn "could not write $(unit_path); run it by hand: sudo install -m 644 <unit> $(unit_path)"
    return 0
  fi
  priv systemctl daemon-reload || warn "daemon-reload failed"
  priv systemctl enable kcaddy >/dev/null 2>&1 || warn "systemctl enable failed"
  if priv systemctl restart kcaddy; then
    SERVICE_STARTED=1
  else
    warn "could not start kcaddy; see: journalctl -u kcaddy -n 50"
  fi
}

verify_install() {
  _out=$("$DIR/bin/kcaddy" version 2>&1) || die "installed binary failed to run: $DIR/bin/kcaddy version"
  case "$_out" in
    "kcaddy "*) ;;
    *) die "unexpected 'kcaddy version' output" ;;
  esac
  say "Installed: $(printf '%s' "$_out" | sed -n 1p)"
  if [ "$SERVICE_STARTED" = 1 ]; then
    _port="${KCADDY_PORT:-7770}"
    _i=0
    while [ "$_i" -lt 30 ]; do
      if curl -fsS -o /dev/null "http://127.0.0.1:$_port/readyz" 2>/dev/null; then
        say "Service is ready on http://127.0.0.1:$_port"
        return 0
      fi
      _i=$((_i + 1))
      sleep 1
    done
    say "Rollback: mv $DIR/bin/kcaddy.prev $DIR/bin/kcaddy"
    die "service did not become ready in 30s; see: journalctl -u kcaddy -n 50"
  fi
  note "service not started; skipping readiness check"
}

# ---------------------------------------------------------------- uninstall

do_uninstall() {
  [ -d "$DIR" ] || die "nothing to uninstall at $DIR"
  if [ ! -e "$DIR/bin/kcaddy" ] && [ ! -d "$DIR/config" ]; then
    die "$DIR does not look like a kcaddy install"
  fi
  say "This removes the kcaddy binary, service and symlink from $DIR."
  confirm "Continue?" y || die "aborted"
  _up=$(unit_path)
  if [ -f "$_up" ]; then
    priv systemctl stop kcaddy 2>/dev/null || true
    priv systemctl disable kcaddy >/dev/null 2>&1 || true
    priv rm -f "$_up" || warn "could not remove $_up"
    priv systemctl daemon-reload 2>/dev/null || true
  fi
  _lk="$(link_dir)/kcaddy"
  if [ -L "$_lk" ] && [ "$(readlink "$_lk")" = "$DIR/bin/kcaddy" ]; then
    if [ -w "$(link_dir)" ] || [ "$(id -u)" = 0 ]; then
      rm -f "$_lk"
    else
      priv rm -f "$_lk" || warn "could not remove $_lk"
    fi
  fi
  rm -f "$DIR/bin/kcaddy" "$DIR/bin/kcaddy.prev" "$DIR"/bin/.kcaddy.new.* 2>/dev/null || true
  rmdir "$DIR/bin" 2>/dev/null || true
  say "Removed binary, service and symlink."

  _del=0
  if [ "$YES" = 1 ]; then
    [ "${KCADDY_ASSUME_DELETE_DATA:-}" = 1 ] && _del=1
  else
    warn "config/.env holds KCADDY_CRYPTO_KEY; without it stored secrets cannot be read."
    confirm "Also move config, data and logs aside (soft delete)?" n && _del=1
  fi
  if [ "$_del" != 1 ]; then
    say "Kept $DIR/config, $DIR/data and $DIR/logs."
    return 0
  fi
  _parent=$(dirname "$DIR")
  _stamp=$(date -u +%Y%m%dT%H%M%SZ)
  _dest="$DIR.removed-$_stamp"
  [ ! -e "$_dest" ] || die "$_dest already exists"
  _d1=$(stat -c %d "$DIR" 2>/dev/null || true)
  _d2=$(stat -c %d "$_parent" 2>/dev/null || true)
  if [ -z "$_d1" ] || [ "$_d1" != "$_d2" ]; then
    die "$DIR is on a different filesystem than $_parent; refusing to move (nothing deleted)"
  fi
  mv "$DIR" "$_dest" || die "rename failed; nothing was deleted"
  chmod 700 "$_dest"
  say "Soft-deleted. Secrets remain at $_dest (mode 700); remove it yourself when sure."
}

# ---------------------------------------------------------------- main

parse_args() {
  YES="${KCADDY_YES:-0}"
  case "$YES" in 1 | true | yes) YES=1 ;; *) YES=0 ;; esac
  DIR="${KCADDY_DIR:-$DEFAULT_DIR}"
  MODE="${KCADDY_MODE:-binary}"
  VERSION="${KCADDY_VERSION:-latest}"
  SERVICE="${KCADDY_SERVICE:-ask}"
  case "$SERVICE" in 1 | true | yes) SERVICE=1 ;; 0 | false | no) SERVICE=0 ;; *) SERVICE=ask ;; esac
  HOST="${KCADDY_HOST:-github.com}"
  REPO="${KCADDY_REPO:-$DEFAULT_REPO}"
  UNINSTALL="${KCADDY_UNINSTALL:-0}"
  case "$UNINSTALL" in 1 | true | yes) UNINSTALL=1 ;; *) UNINSTALL=0 ;; esac
  SYMLINK=1
  while [ $# -gt 0 ]; do
    case "$1" in
      --yes | -y) YES=1 ;;
      --dir | --mode | --version | --host | --repo)
        [ $# -ge 2 ] || die "$1 needs a value"
        case "$1" in
          --dir) DIR="$2" ;;
          --mode) MODE="$2" ;;
          --version) VERSION="$2" ;;
          --host) HOST="$2" ;;
          --repo) REPO="$2" ;;
        esac
        shift
        ;;
      --dir=* | --mode=* | --version=* | --host=* | --repo=*)
        _v="${1#*=}"
        case "$1" in
          --dir=*) DIR="$_v" ;;
          --mode=*) MODE="$_v" ;;
          --version=*) VERSION="$_v" ;;
          --host=*) HOST="$_v" ;;
          --repo=*) REPO="$_v" ;;
        esac
        ;;
      --service) SERVICE=1 ;;
      --no-service) SERVICE=0 ;;
      --no-symlink) SYMLINK=0 ;;
      --uninstall) UNINSTALL=1 ;;
      --help | -h)
        usage
        exit 0
        ;;
      *) die "unknown option: $1 (see --help)" ;;
    esac
    shift
  done
}

main() {
  trap cleanup EXIT
  trap 'exit 130' INT TERM
  parse_args "$@"

  [ "$(uname -s)" = Linux ] || die "only Linux is supported"
  case "$MODE" in binary | source) ;; *) die "--mode must be binary or source" ;; esac
  validate_dir
  validate_repo
  validate_host
  LOCAL_BASE=0
  case "${KCADDY_RELEASE_BASE:-}" in "" | https://*) ;; *) LOCAL_BASE=1 ;; esac

  if [ "$YES" != 1 ] && ! have_tty; then
    die "no terminal available for prompts; re-run with --yes (and flags), or use a terminal"
  fi

  if [ "${KCADDY_PRINT_UNIT:-}" = 1 ]; then
    SVC_USER=$(id -un)
    render_unit
    return 0
  fi

  TMP=$(mk_tmp) || die "cannot create a temp dir"
  TMP_DIRS="$TMP"
  chmod 700 "$TMP"

  if [ "$HOST" = github.com ]; then
    API_BASE="https://api.github.com"
  else
    API_BASE="https://$HOST/api/v3"
  fi

  if [ "$UNINSTALL" = 1 ]; then
    do_uninstall
    return 0
  fi

  if [ -n "${KCADDY_RELEASE_BASE:-}" ]; then
    [ "${KCADDY_ENV:-}" != production ] || die "KCADDY_RELEASE_BASE is refused when KCADDY_ENV=production"
    warn "##############################################################"
    warn "KCADDY_RELEASE_BASE is set: assets come from $KCADDY_RELEASE_BASE"
    warn "NOT from the official release. This is for testing only."
    warn "##############################################################"
    if [ "$YES" != 1 ]; then
      ask "Type 'I UNDERSTAND' to continue" ""
      [ "$REPLY" = "I UNDERSTAND" ] || die "aborted"
    fi
  fi

  detect_arch
  check_glibc
  check_deps
  resolve_version
  say "Installing kcaddy $V ($MODE, linux/$ARCH) into $DIR"
  if [ "$MODE" = source ]; then install_from_source; else install_from_binary; fi
  setup_env
  setup_symlink
  setup_service
  verify_install
  say "Done. Manage with: task start | stop | status | logs | update | uninstall"
}

main "$@"
