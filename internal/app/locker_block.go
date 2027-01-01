package app

// Native block for the dual-wire pulse lock actuator used by locker/cabinet
// controllers (DWQBOX style). The generated helper is platform independent: it
// only calls tile_gpio_write / tile_gpio_read / tile_delay_ms.
func buildLockerBlockDefs() []*BlockDef {
	ioIn, ioOut := inOut()
	return []*BlockDef{
		{
			Type:     "locker.step",
			Name:     "储物柜锁控一步（双线脉冲执行器）",
			Category: CatPeripheral,
			Description: "驱动双线脉冲锁/电磁执行器一步：状态 1→6 按 150/150/150/150/300/300ms 六步时序循环输出方向线与脉冲线，" +
				"状态 7 复位锁定并等待 5s 后回到 0；动作期间检测门磁/到位引脚为高则转入状态 7。复刻 DWQBOX 六路储物柜锁控，也可用于其他双线锁控机构。",
			Inputs: ioIn, Outputs: ioOut,
			Params: []ParamDef{
				pinParam("dir_pin", "方向 / 状态线", "P1.7"),
				pinParam("pulse_pin", "脉冲 / 使能线", "P2.0"),
				pinParam("door_pin", "门磁 / 到位检测引脚", "P5.4"),
				{Key: "state_var", Label: "锁状态变量（0 空闲 / 1~6 动作 / 7 锁定）", Kind: "variable", Default: "B1Open"},
			},
			CodeTemplate: "tile_locker_step(\"{dir_pin}\", \"{pulse_pin}\", \"{door_pin}\", &{state_var});",
			MatchRules:   []string{},
		},
	}
}
