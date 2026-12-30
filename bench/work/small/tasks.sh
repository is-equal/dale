empty() { /usr/bin/true; }
lines() { /usr/bin/seq 1 100000; }
hold() { /bin/sleep 20; }
holdquick() { /bin/sleep 3; }
p1() { /bin/sleep 1; }
p2() { /bin/sleep 1; }
p3() { /bin/sleep 1; }
p4() { /bin/sleep 1; }
p5() { /bin/sleep 1; }
p6() { /bin/sleep 1; }
p7() { /bin/sleep 1; }
p8() { /bin/sleep 1; }
all() {
  local pids=() pid
  for name in p1 p2 p3 p4 p5 p6 p7 p8; do "$name" & pids+=($!); done
  for pid in "${pids[@]}"; do wait "$pid"; done
}
list() { compgen -A function; }
"$1"
