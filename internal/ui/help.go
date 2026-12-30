package ui

func (u *state) helpScreen(c canvas) {
	tr := u.tr
	entries := [][2]string{
		{"1  2  3  4", tr("Overview / history / tree / owners", "总览 / 趋势 / 进程树 / 用户")},
		{"5", tr("System and per-card firmware versions", "系统版本与逐卡固件版本")},
		{"d", tr("Focus cards or processes", "在设备和进程间切换焦点")},
		{"i", tr("Isolate tasks on one card / reset", "只看选中卡的进程 / 清除该筛选")},
		{"g  t  u", tr("Toggle charts, tree or users", "切换趋势、进程树、用户视图")},
		{"Up/Down  j/k", tr("Move selection; wheel also works", "上下移动，也可使用滚轮")},
		{"Tab/S-Tab", tr("Next / previous row", "下一项 / 上一项")},
		{"PgUp/PgDn", tr("Page; Home/End jumps to an edge", "翻页，Home/End 跳到首尾")},
		{"Left/Right", tr("Scroll command text; ^ resets", "横向滚动命令，^ 回到开头")},
		{"Enter", tr("View metrics or filter by owner", "查看详情或筛选用户")},
		{"Esc", tr("Back / clear filter / clear marks", "返回 / 清除筛选 / 清除标记")},
		{"s  F3", tr("Find PID, command, device or user", "搜索进程号、命令、设备或用户")},
		{"Space", tr("Mark or unmark a process (*)", "给进程加星号 * 或取消，可多选")},
		{"v", tr("Marked only / restore list", "只看已标记进程 / 恢复列表")},
		{"*", tr("Local to this session. Jobs keep running.", "只在本次会话生效，不改变任务")},
		{",  .  /", tr("Sort previous / next / reverse", "上个排序列 / 下个排序列 / 反序")},
		{"on ou op og", tr("Sort by HCU / user / PID / VRAM", "按卡号、用户、进程号、显存排序")},
		{"os oc om ot", tr("HCU% / CPU% / RSS / elapsed", "按利用率、CPU、内存、时长排序")},
		{"a  c  f", tr("Auto / compact / full overview", "自动 / 紧凑 / 完整总览")},
		{"z", tr("Chart window: 30/60/120/180 samples", "曲线窗口切换 30/60/120/180 个样本")},
		{"p  +  -", tr("Pause / faster / slower (default 1s)", "暂停采集 / 加快 / 减慢（默认 1 秒）")},
		{"r  F5", tr("Redraw cached sample", "重绘，不增加设备查询")},
		{"?  h  F1", tr("Toggle this help", "显示或关闭帮助")},
		{"q  Ctrl+C", tr("Exit viewer. Jobs keep running.", "退出监控，计算任务继续运行")},
		{"--", tr("Unknown or unsupported metric", "指标未知或设备不支持")},
		{"MiB", tr("Process VRAM across all its cards", "进程在所有卡上占用的显存总量")},
	}
	c.row(2, rail)
	c.put(1, 2, bold(mint).Background(rail), tr("KEYBOARD    read-only monitor", "快捷键    只读监控"))
	u.page = c.h - 5
	u.helpOffset = min(u.helpOffset, max(0, len(entries)-u.page))
	for i := u.helpOffset; i < min(len(entries), u.helpOffset+u.page); i++ {
		y := 3 + i - u.helpOffset
		c.put(2, y, bold(blue), entries[i][0])
		c.put(17, y, ink(white), entries[i][1])
	}
	c.put(1, c.h-1, ink(muted), tr("Esc back   Up / Down scroll   q quit", "Esc 返回   上下键滚动   q 退出"))
}
