package driver

import "syscall"

// dieWithParent has the kernel kill the browser when the thread that started
// it exits, so a bibliomatics process killed outright (SIGKILL) does not
// leave its browser behind. Go keeps its threads alive while the process
// runs, so in practice this is the process's death.
func dieWithParent(attr *syscall.SysProcAttr) { attr.Pdeathsig = syscall.SIGKILL }
