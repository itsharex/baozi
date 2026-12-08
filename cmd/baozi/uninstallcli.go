package main

import (
	"log"
	"os"

	"baozi/internal/config"
)

// handleUninstallFlag 是 `baozi.exe --uninstall` 的实现：不起窗口、不弹确认框，
// 停索引服务 → 删数据目录 → 退出。退出码 0 = 清干净了，非 0 = 中途出错（原因在日志里）。
//
// 给安装器（Inno Setup 的 UninstallDelete / 卸载流程）和"托盘点不出来"的场景留
// 一条无人值守的退路；正常用户走托盘「卸载」，那条路会先弹确认框。
//
// 和 --update-now 一样放在单实例锁之前——它是一次性的短命进程，
// 不该被已经在跑的 Baozi 挡住；但代价是它可能和正在跑的实例同时动数据目录，
// 所以只在安装器流程里用（那时主程序一定没在跑）。
func handleUninstallFlag(args []string) bool {
	if !isUninstallFlag(args) {
		return false
	}
	runUninstall()
	return true
}

// runUninstall 是 --uninstall 的实际工作，一定会以 os.Exit 结束（成功 0，失败 1）。
// 拆出来是为了让 handleUninstallFlag 的返回值路径干净。
func runUninstall() {
	setupLog()
	log.Printf("卸载: --uninstall 开始")

	dir, err := config.Dir()
	if err != nil {
		log.Printf("卸载: 数据目录不可用: %v", err)
		os.Exit(1)
	}

	// 索引服务先停：它是 SYSTEM 常驻的，数据目录一删它会立刻重建，
	// 而且会一直拿着一个没有配置的索引在跑。
	// --uninstall 对"服务不存在"是安全的（cmdUninstall 直接打一行字返回）。
	//
	// 注意权限：Inno Setup 安装器是提权跑的，子进程继承管理员令牌，
	// 所以这里的 --uninstall 不会弹 UAC。非提权环境下 exec 会直接失败，
	// 失败原因记日志、不拦着后面删数据——用户主要目的是"清干净"。
	if indexServiceInstalled() {
		log.Printf("卸载: 停用并删除索引服务")
		p, err := indexServiceExe()
		if err != nil {
			log.Printf("卸载: 找不到 baozi-index.exe，跳过服务卸载: %v", err)
		} else {
			stopErr := runUninstallCommand(p)
			if stopErr != nil {
				log.Printf("卸载: 索引服务没卸掉（继续删数据，但可能需要手动处理）: %v", stopErr)
			}
		}
	}

	closeLog()
	log.Printf("卸载: 删除 %s", dir)
	if err := os.RemoveAll(dir); err != nil {
		log.Printf("卸载: 删除数据目录失败: %v", err)
		os.Exit(1)
	}
	log.Printf("卸载: 完成")
	os.Exit(0)
}
