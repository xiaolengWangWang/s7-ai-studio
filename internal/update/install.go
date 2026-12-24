package update

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	oldSuffix = ".old"           // 被替换下来的旧文件，下次启动时删除
	stageDir  = ".update-staged" // 解压新文件的临时目录，与程序在同一个磁盘上，改名才不会跨盘
	mainExe   = "S7AIStudio.exe"
)

// installZip 用 Windows 绿色版 zip 替换 dir 里的程序文件。zip 里是一个顶层目录
// S7AIStudio-x.y.z-Windows-x64/，下面是 exe 和说明。Windows 不能覆盖正在运行的 exe，
// 但可以改名：旧文件改名为 *.old，新文件放到原位置，任何一步失败都把已改名的文件改回来。
const installLockName = ".update-install-lock"

// Keep the reservation after an incomplete rollback. A subsequent installer
// or startup cleanup must not destroy evidence of an interrupted update.
func acquireInstallLock(dir string)(func(),error){
	lock:=filepath.Join(dir,installLockName)
	if err:=os.Mkdir(lock,0700);err!=nil{return nil,fmt.Errorf("安装目录被占用或等待恢复: %w",err)}
	return func(){_ = os.Remove(lock)},nil
}

func installZip(pkg, dir string) (string, error) {
	release,err:=acquireInstallLock(dir)
	if err!=nil{return "",err}
	needsRecovery:=false
	defer func(){if !needsRecovery{release()}}()
	z, err := zip.OpenReader(pkg)
	if err != nil {
		return "", fmt.Errorf("安装包不是 zip：%w", err)
	}
	defer z.Close()

	stage,err:=os.MkdirTemp(dir,stageDir+"-")
	if err!=nil{return "",fmt.Errorf("程序目录不能写入: %w",err)}
	defer func(){if !needsRecovery{_ = os.RemoveAll(stage)}}()


	// Current release packages contain only these flat regular files. Apply
	// the same policy on every host, including Windows path semantics.
	allowed := map[string]bool{mainExe: true, "README.txt": true, "VERSION.txt": true, "LICENSE": true}
	seen := make(map[string]bool)
	var files []string
	var root string
	var total uint64
	const maxUncompressed = 512 << 20
	if len(z.File) > 8 {
		return "", errors.New("安装包文件数量超出限制")
	}
	for _, f := range z.File {
		if strings.ContainsAny(f.Name, "\\:\x00") {
			return "", fmt.Errorf("安装包里的路径不安全：%s", f.Name)
		}
		if f.FileInfo().IsDir() {
			dirName := strings.TrimSuffix(f.Name, "/")
			if dirName == "" || dirName == "." || dirName == ".." || strings.Contains(dirName, "/") || (root != "" && root != dirName) {
				return "", fmt.Errorf("安装包目录不安全：%s", f.Name)
			}
			root = dirName
			continue
		}
		top, name, ok := strings.Cut(f.Name, "/")
		if !ok || top == "" || top == "." || top == ".." || (root != "" && root != top) ||
			!allowed[name] || seen[name] || !f.Mode().IsRegular() {
			return "", fmt.Errorf("安装包包含不允许的文件：%s", f.Name)
		}
		root = top
		seen[name] = true
		if f.UncompressedSize64 > maxUncompressed-total {
			return "", errors.New("安装包解压大小超出限制")
		}
		total += f.UncompressedSize64
		dst := filepath.Join(stage, name)
		if err := extract(f, dst); err != nil {
			return "", err
		}
		files = append(files, name)
	}

	found := false
	for _, f := range files {
		if strings.EqualFold(f, mainExe) {
			found = true
		}
	}
	if !found {
		return "", fmt.Errorf("安装包里没有 %s", mainExe)
	}

	type moved struct{ target, old string }
	var done []moved
	rollback := func(cause error) error {
		for i := len(done) - 1; i >= 0; i-- {
			m := done[i]
			if err := os.Remove(m.target); err != nil && !os.IsNotExist(err) {
				needsRecovery=true
				cause = errors.Join(cause, fmt.Errorf("回滚删除 %s：%w", m.target, err))
				continue
			}
			if m.old != "" {
				if err := os.Rename(m.old, m.target); err != nil {
					needsRecovery=true
					cause = errors.Join(cause, fmt.Errorf("回滚恢复 %s（备份保留在 %s）：%w", m.target, m.old, err))
				}
			}
		}
		return cause
	}
	for _, rel := range files {
		target := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", rollback(err)
		}
		m := moved{target: target}
		if _,err:=os.Lstat(target+oldSuffix);err==nil{return "",rollback(fmt.Errorf("存在待恢复备份: %s",target+oldSuffix))}else if !os.IsNotExist(err){return "",rollback(err)}
		if info, err := os.Lstat(target); err == nil {
			if !info.Mode().IsRegular() {
				return "", rollback(fmt.Errorf("安装目标不是普通文件：%s", rel))
			}
			m.old = target + oldSuffix
			if err := os.Rename(target, m.old); err != nil {
				return "", rollback(fmt.Errorf("不能替换 %s（%w），请关掉占用它的程序后再试，或手动下载", rel, err))
			}
		} else if !os.IsNotExist(err) {
			return "", rollback(err)
		}
		done = append(done, m)
		if err := os.Rename(filepath.Join(stage, rel), target); err != nil {
			return "", rollback(fmt.Errorf("不能写入 %s：%w", rel, err))
		}
	}
	return filepath.Join(dir, mainExe), nil
}

func extract(f *zip.File, dst string) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if n, err := io.Copy(w, io.LimitReader(r, int64(f.UncompressedSize64)+1)); err != nil || uint64(n) != f.UncompressedSize64 {
		if err == nil {
			err = errors.New("安装包文件实际长度与声明不一致")
		}
		w.Close()
		return err
	}
	return w.Close()
}

// cleanupDir only removes backups of files shipped in the Windows package.
func cleanupDir(dir string) error {
	release,err:=acquireInstallLock(dir);if err!=nil{return err};defer release()
	var errs error
	for _, name := range []string{mainExe, "README.txt", "VERSION.txt", "LICENSE"} {
		target := filepath.Join(dir, name)
		backup := target + oldSuffix
		if _, err := os.Lstat(backup); os.IsNotExist(err) {
			continue
		} else if err != nil {
			errs = errors.Join(errs, err)
			continue
		}
		if info, err := os.Lstat(target); err != nil || !info.Mode().IsRegular() {
			errs = errors.Join(errs, fmt.Errorf("保留备份 %s：目标文件缺失或异常", backup))
			continue
		}
		if err := os.Remove(backup); err != nil && !os.IsNotExist(err) {
			errs = errors.Join(errs, fmt.Errorf("清理备份 %s：%w", backup, err))
		}
	}
	return errs
}

// Restart 启动新安装的程序。调用方随后退出当前进程。
func Restart(target string) error {
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command(target)
		cmd.Dir = filepath.Dir(target)
		return cmd.Start()
	case "darwin":
		return exec.Command("open", "-n", target).Start()
	}
	return errors.ErrUnsupported
}
