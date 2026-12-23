/* Reap detached launcher children (terminals and Firefox) without blocking.
 * The long-running voice service spawns detached children with
 * std.sys.IoChild.detach, which leaves exited direct children as zombies while
 * the parent remains alive; the main loop calls this opportunistically. */
#include <sys/wait.h>

void ov_reap_children(void) {
  int status = 0;
  while (waitpid(-1, &status, WNOHANG) > 0) {
  }
}
