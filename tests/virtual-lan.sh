#!/usr/bin/env bash
# 仅在内部网桥互通。测试镜像只包含本机构建的静态二进制，无需下载基础镜像。
set -euo pipefail
cd "$(dirname "$0")/.."
case "$(docker info --format '{{.OSType}}/{{.Architecture}}')" in
    linux/amd64|linux/x86_64) arch=amd64 ;;
    linux/arm64|linux/aarch64) arch=arm64 ;;
    *) echo 'Use a local Linux Docker engine on amd64 or arm64.' >&2; exit 1 ;;
esac
work=$(mktemp -d /tmp/mouseferry-lan.XXXXXXXX)
name=$(basename "$work" | tr '[:upper:]' '[:lower:]')
network=
image=
cleanup() {
    set +e
    if [[ -n "$network" ]]; then
        for cid in $(docker ps -aq --filter "label=mouseferry.lan=$name"); do
            docker rm -f "$cid" >/dev/null
        done
        docker network rm "$network" >/dev/null
    fi
    if [[ -n "$image" ]]; then docker image rm "$image" >/dev/null; fi
    rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go test -tags virtual_lan -c -o "$work/integration" .
mkdir "$work/data"
network=$(docker network create --internal --driver bridge --subnet 172.29.241.0/24 "$name")
[[ "$(docker network inspect --format '{{.Internal}}' "$network")" == true ]]
image=$(COPYFILE_DISABLE=1 tar -C "$work" -cf - integration |
    docker import --platform "linux/$arch" --change "LABEL mouseferry.lan=$name" -)

run() {
    docker run --rm --network "$network" --ip "172.29.241.$2" --name "$name-$1" \
        --label "mouseferry.lan=$name" --cap-drop ALL --read-only --tmpfs /tmp \
        --user "$(id -u):$(id -g)" --mount "type=bind,src=$work/data,dst=/data" \
        -e "MF_VIRTUAL_LAN=$1" "$image" /integration -test.run '^TestVirtualLAN$' -test.v -test.timeout=90s \
        >"$work/$1.log" 2>&1
}
check() {
    if ! wait "$1"; then
        cat "$work"/*.log >&2
        exit 1
    fi
}
run A-host 10 & host_a=$!
run B-host 12 & host_b=$!
run B-member 13 & member_b=$!
run A-member 11 & member_a=$!
check "$member_a"
run A-restart 21 & restart=$!
check "$host_a"
check "$host_b"
check "$member_b"
check "$restart"
for log in "$work"/*.log; do
    printf '\n%s\n' "$(basename "$log")"
    cat "$log"
    grep -q '^--- PASS: TestVirtualLAN' "$log"
done
echo 'PASS two independent groups, same-name discovery and reconnection at a new IP'
