# t-02: zero-env list — header only, exit 0, no daemon contact.
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
ID=t-02-zero-env-list

out="$(docker dcontext list)"
rc=$?
assert_eq "${rc}" "0" "${ID} exit code"
assert_eq "${out}" "NAME  STATUS  ACTIVE  VERSION  IMAGE  SIZE  CREATED" "${ID} header"
pass "${ID}"
