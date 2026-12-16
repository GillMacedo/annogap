#!/bin/sh
# Shows, on a real kube-apiserver with real workload controllers and Helm,
# the Kubernetes and Helm behavior annogap's messages describe. It isn't
# part of make test, because it needs binaries that CI doesn't download.
#
# KUBEBIN must hold etcd, kube-apiserver, kube-controller-manager, kubectl
# and helm (Helm 3). There is no kubelet or scheduler, so Pods are created
# and stay Pending, which is enough to read their annotations.
#
# Usage: KUBEBIN=/path/to/bin sh tests/cluster/verify.sh
set -u
: "${KUBEBIN:?set KUBEBIN to a directory with the binaries}"
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/annogap-cluster.XXXXXX")
pids=""
cleanup() {
	for p in $pids; do kill "$p" 2>/dev/null; done
	for p in $pids; do wait "$p" 2>/dev/null; done
	rm -rf "$work"
}
trap cleanup EXIT

openssl genrsa -out "$work/sa.key" 2048 2>/dev/null
openssl rsa -in "$work/sa.key" -pubout -out "$work/sa.pub" 2>/dev/null
echo "admintoken,admin,admin,system:masters" > "$work/tokens.csv"
"$KUBEBIN/etcd" --data-dir "$work/etcd" --listen-client-urls http://127.0.0.1:22379 \
	--advertise-client-urls http://127.0.0.1:22379 --listen-peer-urls http://127.0.0.1:22380 > "$work/etcd.log" 2>&1 &
pids="$pids $!"
sleep 3
"$KUBEBIN/kube-apiserver" --etcd-servers http://127.0.0.1:22379 --cert-dir "$work" --secure-port 26443 \
	--bind-address 127.0.0.1 --service-account-issuer https://annogap.test --service-account-key-file "$work/sa.pub" \
	--service-account-signing-key-file "$work/sa.key" --token-auth-file "$work/tokens.csv" \
	--authorization-mode AlwaysAllow --service-cluster-ip-range 10.0.0.0/24 \
	--disable-admission-plugins ServiceAccount > "$work/apiserver.log" 2>&1 &
pids="$pids $!"
export KUBECONFIG="$work/kubeconfig"
export HELM_CACHE_HOME="$work/helm/cache" HELM_CONFIG_HOME="$work/helm/config" HELM_DATA_HOME="$work/helm/data"
k() { "$KUBEBIN/kubectl" "$@"; }
h() { "$KUBEBIN/helm" "$@"; }
k config set-cluster t --server https://127.0.0.1:26443 --insecure-skip-tls-verify > /dev/null
k config set-credentials a --token admintoken > /dev/null
k config set-context c --cluster t --user a --namespace default > /dev/null
k config use-context c > /dev/null
i=0
until k get ns default > /dev/null 2>&1; do
	i=$((i + 1))
	[ $i -gt 60 ] && { echo "kube-apiserver didn't start"; tail "$work/apiserver.log"; exit 1; }
	sleep 1
done
"$KUBEBIN/kube-controller-manager" --kubeconfig "$KUBECONFIG" --controllers=deployment,replicaset,statefulset,job,cronjob \
	--leader-elect=false > "$work/kcm.log" 2>&1 &
pids="$pids $!"

# pod_of SELECTOR waits for a Pod matching the label selector and prints its name.
pod_of() {
	i=0
	while :; do
		p=$(k get pods -n shop -l "$1" -o jsonpath='{.items[0].metadata.name}' 2>/dev/null)
		[ -n "$p" ] && { echo "$p"; return 0; }
		i=$((i + 1))
		[ $i -gt 30 ] && { echo "no pod for $1" >&2; return 1; }
		sleep 1
	done
}
# ann KIND NAME prints the annotation keys of an object, sorted, minus the
# ones Kubernetes or kubectl add.
ann() {
	k get "$1" "$2" -n shop -o go-template='{{range $k, $v := .metadata.annotations}}{{$k}}{{"\n"}}{{end}}' |
		grep -v -e '^kubectl.kubernetes.io/last-applied-configuration$' -e '^deployment.kubernetes.io/' -e '^batch.kubernetes.io/' -e '^cronjob.kubernetes.io/' | sort | tr '\n' ' '
	echo
}

echo "kubectl $(k version --client -o json | sed -n 's/.*"gitVersion": "\(.*\)".*/\1/p' | head -1), kube-apiserver and kube-controller-manager $("$KUBEBIN/kube-controller-manager" --version | cut -d' ' -f2), helm $(h version --template '{{.Version}}')"
echo

echo "1. Annotations on a workload's own metadata don't reach its Pods (examples/shop/app.yaml)"
k create namespace shop > /dev/null
k apply -f "$root/examples/shop/app.yaml" > "$work/apply.out" 2>&1
p=$(pod_of app=api)
echo "  Deployment api: $(ann deploy api)"
echo "  its Pod:        $(ann pod "$p")"
p=$(pod_of app=worker)
echo "  StatefulSet worker's Pod: $(ann pod "$p")"
k create job cleanup-now -n shop --from=cronjob/cleanup > /dev/null
p=$(pod_of job-name=cleanup-now)
echo "  CronJob cleanup's Job (kubectl create job --from): $(ann job cleanup-now)"
echo "  that Job's Pod: $(ann pod "$p")"

echo "2. The API server's answer to the seccomp annotation"
sed -n 's/^Warning: /  Warning: /p' "$work/apply.out"

echo "3. A checksum/ annotation only rolls out new Pods from the pod template"
rs() { k get rs -n shop -l app=api --no-headers 2>/dev/null | wc -l | tr -d ' '; }
echo "  ReplicaSets before: $(rs)"
k annotate deploy api -n shop --overwrite checksum/config=0000000000000001 > /dev/null
sleep 3
echo "  after changing checksum/config in the Deployment's metadata: $(rs)"
k patch deploy api -n shop --type merge -p '{"spec":{"template":{"metadata":{"annotations":{"checksum/config":"0000000000000002"}}}}}' > /dev/null
sleep 3
echo "  after changing it in spec.template.metadata.annotations: $(rs)"

echo "4. Helm hook annotations in a Job's pod template (tests/cluster/chart)"
k create namespace hooks > /dev/null
h install broken "$here/chart" -n hooks --set placement=template > /dev/null 2>&1
echo "  helm get hooks broken: $(h get hooks broken -n hooks | grep -c '^kind:') hooks"
echo "  helm get manifest broken: $(h get manifest broken -n hooks | grep '^kind:' | tr '\n' ' ')"
echo "  helm upgrade with a new image tag:"
h upgrade broken "$here/chart" -n hooks --set placement=template --set tag=1.1 2>&1 | sed -E -e 's/Invalid value: \{.*\}: /Invalid value: {...}: /' -e 's/^/    /'
h install fixed "$here/chart" -n hooks --set placement=top --no-hooks > /dev/null 2>&1
echo "  with the annotations in the Job's own metadata (installed with --no-hooks, as no kubelet runs the Job):"
echo "  helm get hooks fixed: $(h get hooks fixed -n hooks | grep -c '^kind:') hook, $(h get manifest fixed -n hooks | grep -c '^kind:') objects in the manifest"

echo "5. annogap on the live objects (kubectl get -o yaml), after the steps above"
k get deploy,statefulset,cronjob,job,service,ingress,pod -n shop -o yaml > "$work/live.yaml"
(cd "$root" && go run ./plugin/scripts "$work/live.yaml" > "$work/live.out"; go run ./plugin/scripts -json "$work/live.yaml" > "$work/live.json")
head -2 "$work/live.out" | sed 's/^/  /'
echo "  by kind:$(sed -n 's/.*"kind": "\(.*\)",/\1/p' "$work/live.json" | sort | uniq -c | tr -s ' ' | tr '\n' ',' | sed 's/,$//')"
