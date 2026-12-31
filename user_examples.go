//go:build !js

package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// This file adds the 258 user-requested projects to the built-in example
// library. Every project is built from native TileMCU blocks (component init /
// read / write, OLED, UART, AT commands, flow control) so it can be generated
// and compiled, not merely a metadata placeholder.

type ueSensorKind int

const (
	ueDHT22 ueSensorKind = iota
	ueSHT30
	ueDS18B20
	ueNTC
	ueBH1750
	ueMQ135
	ueMQ2
	ueSoil
	ueWaterLevel
	ueUltrasonic
	uePIR
	ueFlame
	ueCO2
	ueBME280
	ueRain
	uePH
	ueTDS
	ueTurbidity
	ueDO
	ueHealth
	ueIMU
	ueIRTemp
	ueTOF
	ueSound
	ueVibration
	ueCurrent
	ueFingerprint
	ueLightADC
	ueTouch
	ueADCRaw
)

type ueActKind int

const (
	ueActFan ueActKind = iota
	ueActPump
	ueActHumidifier
	ueActHeater
	ueActRelay
	ueActBuzzer
	ueActServo
	ueActLed
	ueActCurtain
	ueActMotor
)

type ueReadSpec struct {
	Channel  string
	Variable string
	Label    string
}

type ueRule struct {
	Variable  string
	Op        string
	Threshold string
	Act       ueActKind
	Invert    bool
	Label     string
}

type ueProfile struct {
	Badge          string
	Short          string
	Sensors        []ueSensorKind
	Rules          []ueRule
	AlarmVariable  string
	AlarmOp        string
	AlarmThreshold string
	IoT            bool
	Scope          bool
	NonMCU         bool
	Note           string
}

func ueContainsAny(s string, keys ...string) bool {
	for _, k := range keys {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

func ueAddSensor(p *ueProfile, k ueSensorKind) {
	for _, x := range p.Sensors {
		if x == k {
			return
		}
	}
	p.Sensors = append(p.Sensors, k)
}

func ueAddRule(p *ueProfile, r ueRule) {
	if r.Act == ueActBuzzer && r.Variable == p.AlarmVariable {
		return
	}
	for _, old := range p.Rules {
		if old.Variable == r.Variable && old.Act == r.Act {
			return
		}
	}
	p.Rules = append(p.Rules, r)
}

// classifyUE maps a project title to a meaningful set of native components,
// readings and closed-loop rules. Titles from non-MCU software domains are
// represented by an IoT edge-node firmware that pairs with the host service.
func classifyUE(title string) ueProfile {
	raw := strings.ToLower(strings.ReplaceAll(title, " ", ""))
	p := ueProfile{Short: ueShortTitle(title), Badge: "项目实例"}
	has := func(keys ...string) bool { return ueContainsAny(raw, keys...) }

	p.NonMCU = has("springboot", "spring+", "spring", "vue", "express", "react", "node", "java", "微信小程序", "小程序",
		"yolov8", "yolo", "神经网络", "深度学习", "知识图谱", "大模型", "蚁群算法", "d-fine", "d‑fine", "元特征",
		"视频跟踪", "旅游攻略", "智能客服", "ros")
	p.IoT = has("物联网", "远程", "微信", "小程序", "spring", "vue", "react", "node", "java", "平台", "云",
		"app", "手机", "定位", "gps", "4g", "wifi", "无线", "zigbee", "nb-iot", "web", "在线", "智能家居", "监控系统", "监测系统")

	// ---------- 1. 特种/单一设备优先细分 ----------
	if has("五子棋") {
		p.Badge = "游戏互动"
		ueAddSensor(&p, ueTouch)
		ueAddSensor(&p, ueBH1750)
		ueAddRule(&p, ueRule{Variable: "touch_state", Op: "==", Threshold: "1", Act: ueActBuzzer, Label: "按键落子提示"})
		ueAddRule(&p, ueRule{Variable: "light_lux", Op: "<", Threshold: "120", Act: ueActLed, Label: "暗光补光"})
		p.Note = "触摸按键/光照采集配合 OLED 棋盘提示与蜂鸣器落子反馈。"
		return p
	}
	if has("示波器", "四探针", "数字示波器") {
		p.Badge = "信号测量"
		p.Scope = true
		ueAddSensor(&p, ueADCRaw)
		ueAddSensor(&p, ueBH1750)
		ueAddRule(&p, ueRule{Variable: "adc_raw", Op: ">", Threshold: "3000", Act: ueActBuzzer, Label: "超量程提示"})
		ueAddRule(&p, ueRule{Variable: "light_lux", Op: "<", Threshold: "120", Act: ueActLed, Label: "暗光指示"})
		p.Note = "ADC 模拟信号高速采样、OLED 显示与串口波形数据输出。"
		return p
	}
	if has("音乐", "频谱", "电子琴", "音箱", "语音分类", "声控") {
		p.Badge = "声光互动"
		ueAddSensor(&p, ueSound)
		ueAddSensor(&p, ueBH1750)
		ueAddRule(&p, ueRule{Variable: "sound_val", Op: ">", Threshold: "450", Act: ueActLed, Label: "声音触发律动灯"})
		ueAddRule(&p, ueRule{Variable: "light_lux", Op: "<", Threshold: "120", Act: ueActBuzzer, Label: "暗光提示音"})
		p.Note = "声音强度采样、OLED 频谱/音量显示、声控灯光与蜂鸣提示。"
		return p
	}
	if has("数字示波器") {
		p.Badge = "信号测量"
	}

	// ---------- 2. 智慧农业 / 温室 / 种植 ----------
	if has("植物灌溉", "花盆", "浇灌", "灌溉", "土壤", "蔬菜", "草莓", "大棚", "温室", "农场", "果园", "种植",
		"水肥", "蝴蝶兰", "樱桃", "番茄", "西红柿", "枸杞", "反季节", "花园", "育苗", "农业", "粮仓", "粮食仓储") {
		p.Badge = "智慧农业"
		ueAddSensor(&p, ueDHT22)
		ueAddSensor(&p, ueSoil)
		ueAddSensor(&p, ueBH1750)
		if has("温室", "大棚", "草莓", "番茄", "西红柿", "枸杞", "樱桃", "反季节", "蔬菜", "粮仓", "粮食", "花盆", "蝴蝶兰", "盆栽", "花园", "植物", "草莓大棚") {
			ueAddSensor(&p, ueCO2)
		}
		if has("粮仓", "粮食仓储") {
			ueAddSensor(&p, ueMQ135)
			ueAddRule(&p, ueRule{Variable: "gas_ppm", Op: ">", Threshold: "300", Act: ueActFan, Label: "粮仓异味排风"})
		}
		ueAddRule(&p, ueRule{Variable: "soil_moisture", Op: "<", Threshold: "35", Act: ueActPump, Label: "土壤偏干自动灌溉"})
		ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "30", Act: ueActFan, Label: "高温通风降温"})
		if has("温室", "大棚", "草莓", "番茄", "西红柿", "枸杞", "樱桃", "反季节", "蔬菜", "花盆", "蝴蝶兰") {
			ueAddRule(&p, ueRule{Variable: "humi_pct", Op: "<", Threshold: "45", Act: ueActHumidifier, Label: "低湿雾化加湿"})
			ueAddRule(&p, ueRule{Variable: "co2_ppm", Op: ">", Threshold: "1000", Act: ueActFan, Label: "CO2 超标加强通风"})
		}
		if has("遮光", "窗帘") {
			ueAddRule(&p, ueRule{Variable: "light_lux", Op: ">", Threshold: "30000", Act: ueActCurtain, Label: "强光自动遮阳"})
		} else {
			ueAddRule(&p, ueRule{Variable: "light_lux", Op: "<", Threshold: "150", Act: ueActRelay, Label: "弱光自动补光"})
		}
	} else if has("泳池", "鱼缸", "鱼塘", "虾塘", "水产", "罗非鱼", "水环境", "水质", "饮水机", "热水器", "热水壶",
		"水位", "液位", "水泵", "水箱", "净水", "饮水", "恒温台", "饮品", "冲调") {
		p.Badge = "水质液位"
		ueAddSensor(&p, ueWaterLevel)
		ueAddSensor(&p, ueDS18B20)
		if has("泳池", "鱼缸", "鱼塘", "虾塘", "水产", "罗非鱼", "水环境", "水质") {
			ueAddSensor(&p, ueTDS)
			ueAddSensor(&p, uePH)
			if has("泳池", "鱼缸", "鱼塘", "虾塘", "水产", "罗非鱼", "水环境") {
				ueAddSensor(&p, ueTurbidity)
				ueAddSensor(&p, ueDO)
			}
		} else if has("热水器", "热水壶", "恒温台", "饮品", "冲调", "饮水机") {
			ueAddSensor(&p, ueNTC)
		}
		ueAddRule(&p, ueRule{Variable: "water_pct", Op: "<", Threshold: "30", Act: ueActPump, Label: "低水位自动补水"})
		if has("热水器", "热水壶", "恒温台", "饮品", "冲调") {
			ueAddRule(&p, ueRule{Variable: "temp_c", Op: "<", Threshold: "45", Act: ueActHeater, Label: "低温自动加热"})
			ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "75", Act: ueActFan, Label: "超温散热保护"})
		} else {
			ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "32", Act: ueActFan, Label: "水温过高通风"})
		}
		if has("泳池", "鱼缸", "鱼塘", "虾塘", "水产", "罗非鱼", "水环境", "水质") {
			ueAddRule(&p, ueRule{Variable: "tds_ppm", Op: ">", Threshold: "500", Act: ueActRelay, Label: "TDS 超标换水"})
			ueAddRule(&p, ueRule{Variable: "ph_val", Op: "<", Threshold: "65", Act: ueActPump, Label: "pH 偏酸投药泵"})
		}
		if has("鱼缸", "鱼塘", "虾塘", "水产", "罗非鱼", "水环境") {
			ueAddRule(&p, ueRule{Variable: "do_mg", Op: "<", Threshold: "4", Act: ueActPump, Label: "溶解氧不足增氧"})
		}
		if has("泳池", "水环境", "水质", "鱼缸", "鱼塘") {
			p.AlarmVariable, p.AlarmOp, p.AlarmThreshold = "turbidity_ntu", ">", "50"
		}
	} else if has("气体", "有害气体", "空气质量", "异味", "石化", "矿井", "液化气", "燃气", "有机肥",
		"发酵", "危化品", "火灾", "消防", "防火", "厨房", "烟雾", "火焰") {
		p.Badge = "消防气体"
		ueAddSensor(&p, ueMQ2)
		ueAddSensor(&p, ueFlame)
		ueAddSensor(&p, ueDHT22)
		if has("矿井", "危化品", "石化", "有机肥", "发酵", "有害气体") {
			ueAddSensor(&p, ueMQ135)
			ueAddSensor(&p, ueCO2)
		}
		ueAddRule(&p, ueRule{Variable: "gas_ppm", Op: ">", Threshold: "250", Act: ueActFan, Label: "可燃气体排风"})
		ueAddRule(&p, ueRule{Variable: "flame_val", Op: ">", Threshold: "400", Act: ueActRelay, Label: "明火切断电源"})
		ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "55", Act: ueActFan, Label: "高温排烟降温"})
		p.AlarmVariable, p.AlarmOp, p.AlarmThreshold = "gas_ppm", ">", "400"
	} else if has("门禁", "指纹锁", "门锁", "指纹识别", "无人超市", "收费", "医疗设备管理", "中药存储柜",
		"药盒", "外卖柜", "快递柜", "停车场", "停车", "车位", "车库", "储物", "柜", "安检") {
		p.Badge = "安防门禁"
		ueAddSensor(&p, ueFingerprint)
		ueAddSensor(&p, uePIR)
		if has("停车场", "停车", "车位", "车库", "无人超市", "安检", "外卖柜", "快递柜") {
			ueAddSensor(&p, ueUltrasonic)
		}
		if has("医疗设备", "中药存储柜", "药盒") {
			ueAddSensor(&p, ueDHT22)
			ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "28", Act: ueActFan, Label: "柜内超温排风"})
			ueAddRule(&p, ueRule{Variable: "humi_pct", Op: "<", Threshold: "40", Act: ueActHumidifier, Label: "柜内低湿加湿"})
		}
		ueAddRule(&p, ueRule{Variable: "finger_ok", Op: "==", Threshold: "1", Act: ueActRelay, Label: "指纹验证开锁"})
		ueAddRule(&p, ueRule{Variable: "motion_state", Op: "==", Threshold: "1", Act: ueActBuzzer, Label: "非法闯入报警"})
		if has("停车场", "停车", "车位", "车库") {
			ueAddRule(&p, ueRule{Variable: "dist_cm", Op: "<", Threshold: "30", Act: ueActServo, Label: "车辆接近抬杆"})
		}
	} else if has("心率", "血氧", "健康", "手环", "手表", "老人", "跌倒", "婴儿", "母婴", "监护", "呼吸机",
		"医疗", "助老", "看护", "体温", "睡眠", "失能") {
		p.Badge = "健康监护"
		ueAddSensor(&p, ueHealth)
		ueAddSensor(&p, ueIMU)
		if has("婴儿", "母婴", "床", "老人", "居家", "卧室", "宿舍") {
			ueAddSensor(&p, ueDHT22)
			ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "30", Act: ueActFan, Label: "高温通风降温"})
			ueAddRule(&p, ueRule{Variable: "humi_pct", Op: "<", Threshold: "45", Act: ueActHumidifier, Label: "低湿加湿"})
		}
		ueAddRule(&p, ueRule{Variable: "heart_bpm", Op: ">", Threshold: "110", Act: ueActBuzzer, Label: "心率过高报警"})
		ueAddRule(&p, ueRule{Variable: "spo2_pct", Op: "<", Threshold: "94", Act: ueActRelay, Label: "血氧过低求助"})
		ueAddRule(&p, ueRule{Variable: "pitch_deg", Op: ">", Threshold: "25", Act: ueActBuzzer, Label: "跌倒姿态报警"})
	} else if has("宠物", "猫", "狗", "鹅舍", "鸭舍", "鸡舍", "鸟舍", "竹鼠", "流浪动物", "喂食", "投喂", "猫窝", "猫屋", "宠物箱") {
		p.Badge = "宠物养殖"
		ueAddSensor(&p, ueDHT22)
		ueAddSensor(&p, uePIR)
		if has("喂食", "投喂", "喂食器", "流浪动物", "宠物箱") {
			ueAddSensor(&p, ueUltrasonic)
			ueAddRule(&p, ueRule{Variable: "dist_cm", Op: "<", Threshold: "20", Act: ueActServo, Label: "食盆缺粮出粮"})
		}
		if has("猫窝", "猫屋", "环境", "空气", "异味") {
			ueAddSensor(&p, ueMQ135)
			ueAddRule(&p, ueRule{Variable: "gas_ppm", Op: ">", Threshold: "300", Act: ueActRelay, Label: "异味超标排风"})
		}
		ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "30", Act: ueActFan, Label: "高温通风降温"})
		ueAddRule(&p, ueRule{Variable: "humi_pct", Op: "<", Threshold: "45", Act: ueActHumidifier, Label: "低湿雾化加湿"})
		ueAddRule(&p, ueRule{Variable: "motion_state", Op: "==", Threshold: "1", Act: ueActLed, Label: "宠物活动补光"})
	} else if has("机器人", "小车", "飞行器", "四轴", "云台", "机械臂", "机械手", "倒立摆", "平衡", "循迹",
		"避障", "机器狗", "捡球", "视觉追踪", "运动目标", "追踪", "导盲", "手杖", "垃圾", "巡检") {
		p.Badge = "运动控制"
		ueAddSensor(&p, ueIMU)
		ueAddSensor(&p, ueUltrasonic)
		if has("导盲", "手杖", "避障", "垃圾", "巡检") {
			ueAddSensor(&p, uePIR)
		}
		if has("导盲", "手杖", "巡检") {
			ueAddSensor(&p, ueBH1750)
			ueAddRule(&p, ueRule{Variable: "light_lux", Op: "<", Threshold: "100", Act: ueActLed, Label: "暗光警示灯"})
		}
		ueAddRule(&p, ueRule{Variable: "dist_cm", Op: "<", Threshold: "25", Act: ueActMotor, Invert: true, Label: "障碍接近停车"})
		ueAddRule(&p, ueRule{Variable: "pitch_deg", Op: ">", Threshold: "20", Act: ueActBuzzer, Label: "倾角异常报警"})
		if has("机械臂", "机械手", "云台", "垃圾", "翻蛋") {
			ueAddRule(&p, ueRule{Variable: "dist_cm", Op: "<", Threshold: "15", Act: ueActServo, Label: "目标接近执行机构"})
		}
	} else if has("台灯", "照明", "灯", "窗帘", "遮光", "晾衣", "追光", "太阳能", "光伏", "楼宇节能", "灯光", "全屋智能灯控") {
		p.Badge = "智能照明"
		ueAddSensor(&p, ueBH1750)
		ueAddSensor(&p, ueDHT22)
		if has("窗帘", "遮光", "晾衣") {
			ueAddRule(&p, ueRule{Variable: "light_lux", Op: ">", Threshold: "30000", Act: ueActCurtain, Label: "强光自动遮阳"})
		} else if has("追光", "太阳能", "光伏") {
			ueAddRule(&p, ueRule{Variable: "light_lux", Op: ">", Threshold: "500", Act: ueActServo, Label: "追光云台调整"})
		} else {
			ueAddRule(&p, ueRule{Variable: "light_lux", Op: "<", Threshold: "150", Act: ueActLed, Label: "环境变暗自动开灯"})
		}
		ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "30", Act: ueActFan, Label: "高温通风"})
	} else if has("逆变器", "微电网", "变流", "储能", "配电", "充电桩", "电源", "功耗", "跑步机", "电梯", "传送", "分拣") {
		p.Badge = "电力电子"
		if has("配电", "充电桩", "电源", "储能", "变流") {
			ueAddSensor(&p, ueCurrent)
			ueAddSensor(&p, ueDS18B20)
			ueAddRule(&p, ueRule{Variable: "current_ma", Op: ">", Threshold: "1000", Act: ueActRelay, Label: "过流切断输出"})
			ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "60", Act: ueActFan, Label: "过温散热"})
		} else {
			ueAddSensor(&p, ueNTC)
			ueAddSensor(&p, ueCurrent)
			ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "55", Act: ueActFan, Label: "过温散热"})
			ueAddRule(&p, ueRule{Variable: "current_ma", Op: ">", Threshold: "1200", Act: ueActRelay, Label: "过流保护"})
		}
	} else if has("浴室", "热水器", "饮水机", "饮水", "加湿器", "恒温", "温控", "加热", "孵", "保温", "保鲜") {
		p.Badge = "温控执行"
		ueAddSensor(&p, ueDS18B20)
		ueAddSensor(&p, ueDHT22)
		if has("加湿", "湿度", "保鲜", "恒湿") {
			ueAddRule(&p, ueRule{Variable: "humi_pct", Op: "<", Threshold: "45", Act: ueActHumidifier, Label: "低湿加湿"})
		}
		ueAddRule(&p, ueRule{Variable: "temp_c", Op: "<", Threshold: "25", Act: ueActHeater, Label: "低温加热"})
		ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "32", Act: ueActFan, Label: "高温散热"})
		if has("饮水", "热水") {
			ueAddSensor(&p, ueWaterLevel)
			ueAddRule(&p, ueRule{Variable: "water_pct", Op: "<", Threshold: "30", Act: ueActPump, Label: "低水位补水"})
		}
	} else {
		// Generic environment / indoor monitoring fallback.
		p.Badge = "环境监测"
		ueAddSensor(&p, ueDHT22)
		ueAddSensor(&p, ueBH1750)
		if has("会议室", "教室", "宿舍", "室内", "健康环境", "母婴室", "新居", "办公室", "书房", "卧室", "客厅") {
			ueAddSensor(&p, ueCO2)
			ueAddRule(&p, ueRule{Variable: "co2_ppm", Op: ">", Threshold: "1000", Act: ueActFan, Label: "CO2 超标换气"})
		}
		if has("衣柜", "衣帽间", "鞋柜", "储物") {
			ueAddRule(&p, ueRule{Variable: "humi_pct", Op: ">", Threshold: "70", Act: ueActFan, Label: "潮湿排风除湿"})
		} else {
			ueAddRule(&p, ueRule{Variable: "humi_pct", Op: "<", Threshold: "45", Act: ueActHumidifier, Label: "低湿加湿"})
		}
		ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "30", Act: ueActFan, Label: "高温通风降温"})
		ueAddRule(&p, ueRule{Variable: "light_lux", Op: "<", Threshold: "150", Act: ueActRelay, Label: "弱光自动补光"})
		if has("新居", "甲醛", "有害") {
			p.AlarmVariable, p.AlarmOp, p.AlarmThreshold = "gas_ppm", ">", "300"
		}
		ueAddSensor(&p, ueMQ135)
		ueAddRule(&p, ueRule{Variable: "gas_ppm", Op: ">", Threshold: "300", Act: ueActBuzzer, Label: "空气质量超标报警"})
	}

	// Software/web/app titles: make the firmware role explicit instead of
	// pretending the firmware implements the web or algorithm service.
	if p.NonMCU {
		p.IoT = true
		if len(p.Sensors) == 0 {
			ueAddSensor(&p, ueDHT22)
			ueAddSensor(&p, ueBH1750)
			ueAddRule(&p, ueRule{Variable: "temp_c", Op: ">", Threshold: "30", Act: ueActFan, Label: "高温通风"})
			ueAddRule(&p, ueRule{Variable: "humi_pct", Op: "<", Threshold: "45", Act: ueActHumidifier, Label: "低湿加湿"})
		}
		p.Note = "原题为 Web/小程序/算法平台类项目，本工程用 TileMCU 实现其物联网硬件侧终端（传感器采集 + OLED 显示 + ESP8266/MQTT 上报 + 闭环执行），软件端可对接同一 MQTT 主题。"
	} else if p.Note == "" {
		if p.IoT {
			p.Note = "在原 MCU 控制基础上增加 ESP8266 AT 联网与 MQTT 遥测，可作为远程监测节点直接使用。"
		} else {
			p.Note = "采用原生积木搭建采集—显示—阈值判断—执行闭环，可直接生成 Keil 工程并二次修改。"
		}
	}
	return p
}

func ueShortTitle(title string) string {
	s := strings.TrimSpace(title)
	for _, pre := range []string{
		"基于STM32的", "基于stm32的", "基于Stm32的", "基于STM32设计的", "基于stm32设计的",
		"基于ESP32的", "基于esp32的", "基于单片机的", "基于S32K的", "基于嵌入式", "基于物联网技术的", "基于物联网的",
		"基于RTOS+LVGL的", "基于FreeRTOS+LVGL的", "基于FreeRTOS的", "基于AI与物联网的", "基于AI的", "基于GPS的",
		"基于ASRpro的", "面向老年群体的", "面向智能靶场的", "基于", "面向",
	} {
		if strings.HasPrefix(s, pre) {
			s = strings.TrimPrefix(s, pre)
			break
		}
	}
	for _, suf := range []string{"设计与实现", "的设计与实现", "设计", "系统的设计", "系统设计", "控制系统", "监控系统", "系统", "的实现"} {
		if strings.HasSuffix(s, suf) {
			s = strings.TrimSuffix(s, suf)
			break
		}
	}
	if s == "" {
		s = "TileMCU"
	}
	r := []rune(s)
	if len(r) > 8 {
		r = r[:8]
	}
	return string(r)
}

func ueSensorInfo(k ueSensorKind) (component, model, instance string, readings []ueReadSpec, initExtra map[string]string) {
	switch k {
	case ueDHT22:
		return "dht", "DHT22", "dht1", []ueReadSpec{{Channel: "temperature", Variable: "temp_c", Label: "温度"}, {Channel: "humidity", Variable: "humi_pct", Label: "湿度"}}, nil
	case ueSHT30:
		return "th_i2c", "SHT30", "sht1", []ueReadSpec{{Channel: "temperature", Variable: "temp_c", Label: "温度"}, {Channel: "humidity", Variable: "humi_pct", Label: "湿度"}}, map[string]string{"bus": "I2C1", "address": "0x44", "pin": "-", "scl": "PB6", "sda": "PB7"}
	case ueDS18B20:
		return "ds18b20", "DS18B20", "ds1", []ueReadSpec{{Channel: "temperature", Variable: "temp_c", Label: "温度"}}, nil
	case ueNTC:
		return "ntc", "NTC 10K", "ntc1", []ueReadSpec{{Channel: "temperature", Variable: "temp_c", Label: "温度"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case ueBH1750:
		return "light_i2c", "BH1750FVI", "light1", []ueReadSpec{{Channel: "lux", Variable: "light_lux", Label: "光照"}}, map[string]string{"bus": "I2C1", "address": "0x23", "pin": "-", "scl": "PB6", "sda": "PB7"}
	case ueMQ135:
		return "mq_gas", "MQ-135", "mq135", []ueReadSpec{{Channel: "ppm", Variable: "gas_ppm", Label: "空气质量"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case ueMQ2:
		return "mq_gas", "MQ-2", "mq2", []ueReadSpec{{Channel: "ppm", Variable: "gas_ppm", Label: "烟雾气体"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case ueSoil:
		return "soil", "电容式土壤湿度", "soil1", []ueReadSpec{{Channel: "moisture", Variable: "soil_moisture", Label: "土壤湿度"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case ueWaterLevel:
		return "liquid_level", "水位传感器", "water1", []ueReadSpec{{Channel: "percent", Variable: "water_pct", Label: "水位"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case ueUltrasonic:
		return "ultrasonic", "HC-SR04", "us1", []ueReadSpec{{Channel: "distance", Variable: "dist_cm", Label: "距离"}}, map[string]string{"bus": "GPIO", "address": "-"}
	case uePIR:
		return "pir", "HC-SR501", "pir1", []ueReadSpec{{Channel: "motion", Variable: "motion_state", Label: "人体感应"}}, map[string]string{"bus": "GPIO", "address": "-"}
	case ueFlame:
		return "flame", "火焰传感器", "flame1", []ueReadSpec{{Channel: "flame", Variable: "flame_val", Label: "火焰"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case ueCO2:
		return "co2_uart", "JW01", "co2_1", []ueReadSpec{{Channel: "co2", Variable: "co2_ppm", Label: "CO2"}}, map[string]string{"bus": "USART3", "address": "-", "pin": "-", "tx": "PB10", "rx": "PB11"}
	case ueBME280:
		return "env_pressure", "BME280", "env1", []ueReadSpec{{Channel: "temperature", Variable: "temp_c", Label: "温度"}, {Channel: "pressure", Variable: "press_hpa", Label: "气压"}}, map[string]string{"bus": "I2C1", "address": "0x76", "pin": "-", "scl": "PB6", "sda": "PB7"}
	case ueRain:
		return "rain", "FC-37", "rain1", []ueReadSpec{{Channel: "rain", Variable: "rain_val", Label: "雨量"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case uePH:
		return "ph", "PH-4502C", "ph1", []ueReadSpec{{Channel: "ph", Variable: "ph_val", Label: "pH"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case ueTDS:
		return "tds", "SEN0244", "tds1", []ueReadSpec{{Channel: "tds", Variable: "tds_ppm", Label: "TDS"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case ueTurbidity:
		return "turbidity", "TS-300B", "turb1", []ueReadSpec{{Channel: "ntu", Variable: "turbidity_ntu", Label: "浊度"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case ueDO:
		return "dissolved_oxygen", "SEN0237", "do1", []ueReadSpec{{Channel: "do", Variable: "do_mg", Label: "溶解氧"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case ueHealth:
		return "biomed", "MAX30102", "max30102_1", []ueReadSpec{{Channel: "heart_rate", Variable: "heart_bpm", Label: "心率"}, {Channel: "spo2", Variable: "spo2_pct", Label: "血氧"}}, map[string]string{"bus": "I2C1", "address": "0x57", "pin": "-", "scl": "PB6", "sda": "PB7"}
	case ueIMU:
		return "imu", "MPU6050", "imu1", []ueReadSpec{{Channel: "pitch", Variable: "pitch_deg", Label: "俯仰角"}}, map[string]string{"bus": "I2C1", "address": "0x68", "pin": "-", "scl": "PB6", "sda": "PB7"}
	case ueIRTemp:
		return "ir_temp", "MLX90614", "irtemp1", []ueReadSpec{{Channel: "temperature", Variable: "irtemp_c", Label: "红外温度"}}, map[string]string{"bus": "I2C1", "address": "0x5A", "pin": "-", "scl": "PB6", "sda": "PB7"}
	case ueTOF:
		return "tof", "VL53L0X", "tof1", []ueReadSpec{{Channel: "distance", Variable: "dist_mm", Label: "ToF 距离"}}, map[string]string{"bus": "I2C1", "address": "0x29", "pin": "-", "scl": "PB6", "sda": "PB7"}
	case ueSound:
		return "sound", "KY-037", "sound1", []ueReadSpec{{Channel: "sound", Variable: "sound_val", Label: "声音"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case ueVibration:
		return "vibration", "SW-420", "vib1", []ueReadSpec{{Channel: "count", Variable: "vib_count", Label: "震动"}}, map[string]string{"bus": "GPIO", "address": "-"}
	case ueCurrent:
		return "power_i2c", "INA219", "ina219_1", []ueReadSpec{{Channel: "current", Variable: "current_ma", Label: "电流"}}, map[string]string{"bus": "I2C1", "address": "0x40", "pin": "-", "scl": "PB6", "sda": "PB7"}
	case ueFingerprint:
		return "fingerprint", "AS608", "fp1", []ueReadSpec{{Channel: "match", Variable: "finger_ok", Label: "指纹"}}, map[string]string{"bus": "USART3", "address": "-", "pin": "-", "tx": "PB10", "rx": "PB11"}
	case ueLightADC:
		return "light_adc", "GL5528", "ldr1", []ueReadSpec{{Channel: "lux", Variable: "light_lux", Label: "光照"}}, map[string]string{"bus": "ADC1", "address": "-"}
	case ueTouch:
		return "touch", "TTP223", "touch1", []ueReadSpec{{Channel: "state", Variable: "touch_state", Label: "触摸"}}, map[string]string{"bus": "GPIO", "address": "-"}
	case ueADCRaw:
		return "light_adc", "GL5528", "adc1", []ueReadSpec{{Channel: "raw", Variable: "adc_raw", Label: "采样值"}}, map[string]string{"bus": "ADC1", "address": "-"}
	}
	return "dht", "DHT22", "dht1", []ueReadSpec{{Channel: "temperature", Variable: "temp_c", Label: "温度"}}, nil
}

func ueSensorLabel(k ueSensorKind) string {
	switch k {
	case ueDHT22:
		return "DHT22 温湿度"
	case ueSHT30:
		return "SHT30 温湿度"
	case ueDS18B20:
		return "DS18B20 温度"
	case ueNTC:
		return "NTC 温度"
	case ueBH1750:
		return "BH1750 光照"
	case ueMQ135:
		return "MQ-135 空气质量"
	case ueMQ2:
		return "MQ-2 烟雾气体"
	case ueSoil:
		return "土壤湿度"
	case ueWaterLevel:
		return "水位传感器"
	case ueUltrasonic:
		return "HC-SR04 超声波"
	case uePIR:
		return "HC-SR501 人体感应"
	case ueFlame:
		return "火焰传感器"
	case ueCO2:
		return "JW01 CO2"
	case ueBME280:
		return "BME280 气压环境"
	case ueRain:
		return "FC-37 雨滴"
	case uePH:
		return "pH 传感器"
	case ueTDS:
		return "TDS 传感器"
	case ueTurbidity:
		return "浊度传感器"
	case ueDO:
		return "溶解氧传感器"
	case ueHealth:
		return "MAX30102 心率血氧"
	case ueIMU:
		return "MPU6050 姿态"
	case ueIRTemp:
		return "MLX90614 红外测温"
	case ueTOF:
		return "VL53L0X 激光测距"
	case ueSound:
		return "KY-037 声音"
	case ueVibration:
		return "SW-420 震动"
	case ueCurrent:
		return "INA219 电流"
	case ueFingerprint:
		return "AS608 指纹"
	case ueLightADC:
		return "光敏电阻"
	case ueTouch:
		return "TTP223 触摸"
	case ueADCRaw:
		return "ADC 信号采样"
	}
	return "传感器"
}

type ueActuatorInfo struct {
	Component, Model, Instance string
	InitParams                 map[string]string
	OnChannel, OnValue         string
	OffChannel, OffValue       string
	Label                      string
}

func ueActuatorSpec(k ueActKind) ueActuatorInfo {
	switch k {
	case ueActFan:
		return ueActuatorInfo{"fan", "风扇", "fan1", map[string]string{"pin": "PA6", "bus": "TIM3", "address": "-"}, "speed", "80", "speed", "0", "风扇"}
	case ueActPump:
		return ueActuatorInfo{"pump", "水泵", "pump1", map[string]string{"pin": "PB8", "bus": "GPIO", "address": "-"}, "speed", "80", "speed", "0", "水泵"}
	case ueActHumidifier:
		return ueActuatorInfo{"humidifier", "雾化加湿器", "humid1", map[string]string{"pin": "PA4", "bus": "GPIO", "address": "-"}, "speed", "80", "speed", "0", "雾化加湿器"}
	case ueActHeater:
		return ueActuatorInfo{"heater", "加热模块", "heater1", map[string]string{"pin": "PA5", "pin2": "PA7", "bus": "GPIO", "address": "-"}, "high", "1", "off", "0", "加热模块"}
	case ueActRelay:
		return ueActuatorInfo{"relay", "SRD-05VDC-SL-C", "relay1", map[string]string{"pin": "PB12", "bus": "GPIO", "address": "-"}, "on_off", "1", "on_off", "0", "继电器"}
	case ueActBuzzer:
		return ueActuatorInfo{"buzzer", "有源蜂鸣器", "buzzer1", map[string]string{"pin": "PB13", "bus": "GPIO", "address": "-"}, "on_off", "1", "on_off", "0", "蜂鸣器"}
	case ueActServo:
		return ueActuatorInfo{"servo", "SG90", "servo1", map[string]string{"pin": "PA8", "bus": "TIM3", "address": "-"}, "angle", "90", "angle", "0", "舵机"}
	case ueActLed:
		return ueActuatorInfo{"led", "LED", "led1", map[string]string{"pin": "PA11", "bus": "GPIO", "address": "-"}, "on_off", "1", "on_off", "0", "LED 指示灯"}
	case ueActCurtain:
		return ueActuatorInfo{"curtain", "遮光帘", "curtain1", map[string]string{"pin": "PA15", "pin2": "PB3", "pin3": "PB4", "bus": "GPIO", "address": "-"}, "action", "open", "action", "close", "遮光帘"}
	case ueActMotor:
		return ueActuatorInfo{"motor", "直流电机", "motor1", map[string]string{"pin": "PB9", "bus": "TIM4", "address": "-"}, "forward", "60", "stop", "1", "直流电机"}
	}
	return ueActuatorInfo{"relay", "SRD-05VDC-SL-C", "relay1", map[string]string{"pin": "PB12", "bus": "GPIO", "address": "-"}, "on_off", "1", "on_off", "0", "继电器"}
}

func (p ueProfile) describe() string {
	var parts []string
	for _, s := range p.Sensors {
		parts = append(parts, ueSensorLabel(s))
	}
	acts := map[ueActKind]bool{}
	for _, r := range p.Rules {
		if !acts[r.Act] {
			acts[r.Act] = true
			parts = append(parts, ueActuatorSpec(r.Act).Label)
		}
	}
	if p.AlarmVariable != "" {
		parts = append(parts, "蜂鸣报警")
	}
	if p.IoT {
		parts = append(parts, "ESP8266 AT/MQTT")
	}
	parts = append(parts, "SSD1306 OLED", "USART1 遥测")
	if p.Note != "" {
		return p.Note + " 组件：" + strings.Join(parts, "、") + "。"
	}
	return p.Badge + "项目：" + strings.Join(parts, "、") + "。"
}

type uePinAlloc struct {
	adcIdx, gpioIdx int
}

func (a *uePinAlloc) nextADC() string {
	pins := []string{"PA0", "PA1", "PB0", "PB1"}
	p := pins[a.adcIdx%len(pins)]
	a.adcIdx++
	return p
}

func (a *uePinAlloc) nextGPIO() string {
	pins := []string{"PB15", "PB14", "PA12", "PB5", "PB2"}
	p := pins[a.gpioIdx%len(pins)]
	a.gpioIdx++
	return p
}

type ueTail struct {
	from string
	port string
}

type ueBuilder struct {
	p     *Project
	main  *Routine
	tails []ueTail
	y     float32
}

func (b *ueBuilder) add(blockType, label string, params map[string]string) *Block {
	b.y += 96
	blk := b.p.AddBlock(b.main, blockType, 60, b.y)
	if blk == nil {
		return nil
	}
	if label != "" {
		blk.Label = label
	}
	for k, v := range params {
		blk.Params[k] = v
	}
	return blk
}

func (b *ueBuilder) connectTails(to string) {
	for _, t := range b.tails {
		b.p.AddEdge(b.main, t.from, t.port, to, "in")
	}
	b.tails = nil
}

func (b *ueBuilder) addLinear(blockType, label string, params map[string]string) *Block {
	blk := b.add(blockType, label, params)
	if blk == nil {
		return nil
	}
	b.connectTails(blk.ID)
	b.tails = []ueTail{{from: blk.ID, port: "out"}}
	return blk
}

type ueBlockSpec struct {
	Type   string
	Label  string
	Params map[string]string
}

func (b *ueBuilder) buildBranch(start []ueTail, specs []ueBlockSpec) []ueTail {
	tails := start
	for _, s := range specs {
		blk := b.add(s.Type, s.Label, s.Params)
		if blk == nil {
			continue
		}
		old := tails
		tails = nil
		for _, t := range old {
			b.p.AddEdge(b.main, t.from, t.port, blk.ID, "in")
		}
		tails = []ueTail{{from: blk.ID, port: "out"}}
	}
	return tails
}

func (b *ueBuilder) addIf(cond string, trueSpecs, falseSpecs []ueBlockSpec) {
	ifb := b.addLinear("flow.if", "条件判断", map[string]string{"condition": cond})
	if ifb == nil {
		return
	}
	trueTails := b.buildBranch([]ueTail{{from: ifb.ID, port: "true"}}, trueSpecs)
	falseTails := b.buildBranch([]ueTail{{from: ifb.ID, port: "false"}}, falseSpecs)
	b.tails = append([]ueTail{}, trueTails...)
	b.tails = append(b.tails, falseTails...)
	b.tails = append(b.tails, ueTail{from: ifb.ID, port: "next"})
}

type ueSensorInst struct {
	Component, Model, Instance string
	Readings                   []ueReadSpec
}

func (b *ueBuilder) addSensor(k ueSensorKind, alloc *uePinAlloc) *ueSensorInst {
	comp, model, inst, reads, extra := ueSensorInfo(k)
	params := map[string]string{"component": comp, "instance": inst, "model": model, "bus": "GPIO", "address": "-"}
	switch k {
	case ueDHT22, ueDS18B20, uePIR, ueVibration, ueTouch, ueUltrasonic, ueFingerprint:
		if k == ueFingerprint {
			params["bus"] = "USART3"
			params["tx"] = "PB10"
			params["rx"] = "PB11"
			params["pin"] = "-"
		} else if k == ueUltrasonic {
			params["pin"] = alloc.nextGPIO()
			params["pin2"] = alloc.nextGPIO()
		} else {
			params["pin"] = alloc.nextGPIO()
		}
	}
	if extra != nil {
		for kk, vv := range extra {
			params[kk] = vv
		}
	}
	if comp == "mq_gas" || comp == "soil" || comp == "liquid_level" || comp == "flame" || comp == "rain" ||
		comp == "ph" || comp == "tds" || comp == "turbidity" || comp == "dissolved_oxygen" ||
		comp == "light_adc" || comp == "sound" || comp == "ntc" {
		params["pin"] = alloc.nextADC()
		params["bus"] = "ADC1"
		params["address"] = "-"
	}
	if extra != nil {
		for kk, vv := range extra {
			params[kk] = vv
		}
	}
	b.addLinear("component.init", ueSensorLabel(k)+" 初始化", params)
	return &ueSensorInst{Component: comp, Model: model, Instance: inst, Readings: reads}
}

func buildUserExample(title string) *Project {
	prof := classifyUE(title)
	p := NewProject(title, DefaultChipName)
	p.Description = prof.describe()
	main := p.Main()
	b := &ueBuilder{p: p, main: main, y: 0}
	alloc := &uePinAlloc{}

	// ---------------- init chain ----------------
	sensors := map[ueSensorKind]*ueSensorInst{}
	for _, k := range prof.Sensors {
		sensors[k] = b.addSensor(k, alloc)
	}
	actMap := map[ueActKind]bool{}
	var acts []ueActKind
	ensureAct := func(k ueActKind) {
		if actMap[k] {
			return
		}
		actMap[k] = true
		acts = append(acts, k)
	}
	for _, r := range prof.Rules {
		ensureAct(r.Act)
	}
	hasAlarm := prof.AlarmVariable != ""
	if hasAlarm {
		ensureAct(ueActBuzzer)
	}
	if len(acts) == 0 {
		ensureAct(ueActRelay)
	}
	for _, a := range acts {
		info := ueActuatorSpec(a)
		params := map[string]string{"component": info.Component, "instance": info.Instance, "model": info.Model}
		for kk, vv := range info.InitParams {
			params[kk] = vv
		}
		b.addLinear("component.init", info.Label+" 初始化", params)
	}
	b.addLinear("oled.init", "SSD1306 OLED 初始化", map[string]string{
		"instance": "ssd1306", "interface": "I2C", "bus": "I2C1", "address": "0x3C",
		"driver": "SSD1306", "width": "128", "height": "64",
		"scl": "", "sda": "", "sck": "", "mosi": "", "miso": "", "cs": "",
	})
	b.addLinear("uart.init", "USART1 调试串口", map[string]string{
		"instance": "USART1", "baud": "115200", "tx": "PA9", "rx": "PA10",
	})
	if prof.IoT {
		b.addLinear("uart.init", "USART2 WiFi 串口", map[string]string{
			"instance": "USART2", "baud": "115200", "tx": "PA2", "rx": "PA3",
		})
		b.addLinear("component.init", "ESP8266 WiFi 模组", map[string]string{
			"component": "esp8266", "instance": "wifi1", "model": "ESP-01S", "pin": "-", "bus": "USART2", "address": "-",
		})
		b.addLinear("at.command", "AT 模组检测", map[string]string{
			"instance": "USART2", "command": "AT", "expect": "OK", "timeout_ms": "1000",
			"variable": "at_ok", "response": "at_resp",
		})
		b.addLinear("at.wifi_join", "连接 WiFi 热点", map[string]string{
			"instance": "USART2", "ssid": "TileMCU_WiFi", "password": "12345678", "timeout_ms": "15000", "variable": "wifi_ok",
		})
	}

	// ---------------- main loop ----------------
	loop := b.addLinear("flow.loop", "主循环", map[string]string{"condition": "1"})
	if loop != nil {
		b.tails = []ueTail{{from: loop.ID, port: "body"}}
	}

	var allReads []ueReadSpec
	for _, k := range prof.Sensors {
		inst := sensors[k]
		for _, rd := range inst.Readings {
			b.addLinear("component.read", rd.Label, map[string]string{
				"component": inst.Component, "instance": inst.Instance, "model": inst.Model,
				"channel": rd.Channel, "variable": rd.Variable,
			})
			allReads = append(allReads, rd)
		}
	}
	if len(allReads) == 0 {
		fallback := ueSensorInst{Component: "dht", Model: "DHT22", Instance: "dht1", Readings: []ueReadSpec{{Channel: "temperature", Variable: "temp_c", Label: "温度"}}}
		b.addLinear("component.read", "温度", map[string]string{"component": fallback.Component, "instance": fallback.Instance, "model": fallback.Model, "channel": "temperature", "variable": "temp_c"})
		allReads = fallback.Readings
	}

	b.addLinear("oled.show", "OLED 标题", map[string]string{
		"instance": "ssd1306", "col": "0", "font": "16x16", "layout": "单行", "line": "1", "mode": "文本", "text": prof.Short,
	})
	line := 2
	for _, rd := range allReads {
		if line > 4 {
			break
		}
		b.addLinear("oled.show", "OLED "+rd.Label, map[string]string{
			"instance": "ssd1306", "col": "0", "font": "16x16", "layout": "单行",
			"line": strconv.Itoa(line), "mode": "数字", "text": rd.Variable,
		})
		line++
	}

	actionSpec := func(info ueActuatorInfo, on bool, label string) ueBlockSpec {
		ch, val := info.OnChannel, info.OnValue
		if !on {
			ch, val = info.OffChannel, info.OffValue
		}
		return ueBlockSpec{
			Type:  "component.write",
			Label: label,
			Params: map[string]string{
				"component": info.Component, "instance": info.Instance, "model": info.Model,
				"channel": ch, "value": val,
			},
		}
	}
	for _, r := range prof.Rules {
		info := ueActuatorSpec(r.Act)
		cond := fmt.Sprintf("%s %s %s", r.Variable, r.Op, r.Threshold)
		var trueSpec, falseSpec ueBlockSpec
		if r.Invert {
			// Inverted rule: condition true drives the actuator to its safe/off action.
			trueSpec = actionSpec(info, false, r.Label+" 触发")
			falseSpec = actionSpec(info, true, r.Label+" 恢复")
		} else {
			trueSpec = actionSpec(info, true, r.Label+" 开启")
			falseSpec = actionSpec(info, false, r.Label+" 关闭")
		}
		b.addIf(cond, []ueBlockSpec{trueSpec}, []ueBlockSpec{falseSpec})
	}
	if hasAlarm {
		info := ueActuatorSpec(ueActBuzzer)
		cond := fmt.Sprintf("%s %s %s", prof.AlarmVariable, prof.AlarmOp, prof.AlarmThreshold)
		b.addIf(cond, []ueBlockSpec{actionSpec(info, true, "报警蜂鸣 开启")}, []ueBlockSpec{actionSpec(info, false, "报警蜂鸣 关闭")})
	}

	primaryVar := allReads[0].Variable
	b.addLinear("uart.send", "串口周期遥测", map[string]string{
		"instance": "USART1", "data": "[" + prof.Short + "] %d\n", "args": primaryVar, "encoding": "GBK（串口助手默认）",
	})
	if prof.Scope {
		b.addLinear("scope.uart_dump", "串口波形输出", map[string]string{"instance": "USART1", "max_points": "32"})
	}
	if prof.IoT {
		b.addLinear("at.mqtt_publish", "MQTT 上报状态", map[string]string{
			"instance": "USART2", "topic": "tilemcu/example/telemetry", "payload": "{\"online\":1}",
			"qos": "0", "timeout_ms": "5000", "variable": "mqtt_ok",
		})
	}
	b.addLinear("flow.delay", "主循环延时 1000ms", map[string]string{"ms": "1000"})
	return p
}

func ueNormalizeTitle(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	s = strings.NewReplacer(" ", "", "\t", "", "‑", "-", "＋", "+", "（", "(", "）", ")").Replace(s)
	return s
}

func init() {
	const exampleCategory = "示例库"
	foundCategory := false
	for _, c := range TemplateCategoryOrder {
		if c == exampleCategory {
			foundCategory = true
			break
		}
	}
	if !foundCategory {
		TemplateCategoryOrder = append(TemplateCategoryOrder, exampleCategory)
	}
	existing := map[string]bool{}
	for _, t := range presetProjectTemplateMeta {
		existing[ueNormalizeTitle(t.Name)] = true
	}
	for i, title := range ueProjectTitles {
		// Other example-library entries may already cover a title; avoid showing
		// duplicate cards for the same project name.
		if existing[ueNormalizeTitle(title)] {
			continue
		}
		id := fmt.Sprintf("ue-%03d", i+1)
		titleCopy := title
		short := ueShortTitle(title)
		presetProjectTemplateMeta = append(presetProjectTemplateMeta, ProjectTemplate{
			ID:          id,
			Name:        titleCopy,
			Category:    exampleCategory,
			Badge:       short,
			Chip:        DefaultChipName,
			Description: classifyUE(titleCopy).describe(),
			Build:       presetJSONBuilder(id),
		})
	}
}

// keep imports used across build tags / future edits.
var _ = utf8.RuneCountInString
