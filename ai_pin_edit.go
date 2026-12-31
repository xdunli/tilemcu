package main

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	aiPinTokenRe    = regexp.MustCompile(`(?i)(?:P[A-Z]\d+|GPIO\d+|P\d+\.\d+)`)
	aiPinPairRe     = regexp.MustCompile(`(?is)scl\s*(?:/|、|,|，|和|与|及|&)\s*sda[^\n]{0,24}?(P[A-Z]\d+|GPIO\d+|P\d+\.\d+)[^\n]{0,24}?(P[A-Z]\d+|GPIO\d+|P\d+\.\d+)`)
	aiPinSCLNamedRe = regexp.MustCompile(`(?i)(?:scl)\s*(?:引脚)?\s*(?:改到|改为|改成|改|换到|换成|接|用|->|→|=|:|：)?\s*(P[A-Z]\d+|GPIO\d+|P\d+\.\d+)`)
	aiPinSDANamedRe = regexp.MustCompile(`(?i)(?:sda)\s*(?:引脚)?\s*(?:改到|改为|改成|改|换到|换成|接|用|->|→|=|:|：)?\s*(P[A-Z]\d+|GPIO\d+|P\d+\.\d+)`)
)

func aiChatLastUserText(p *Project) string {
	if p == nil {
		return ""
	}
	for i := len(p.AIChat) - 1; i >= 0; i-- {
		if p.AIChat[i].Role == "user" {
			return p.AIChat[i].Content
		}
	}
	return ""
}

// aiExtractI2CPinChange understands direct requests such as
// "I2C改PA6PA7", "SCL改PA6，SDA改PA7", or "I2C SCL=PA6 SDA=PA7".
// It returns requested=false for unrelated conversation.
func aiExtractI2CPinChange(text string) (scl, sda string, requested bool) {
	if strings.ContainsAny(text, "?？") || strings.Contains(text, "吗") {
		return "", "", false
	}
	low := strings.ToLower(text)
	isI2C := strings.Contains(low, "i2c") || strings.Contains(low, "iic") || strings.Contains(low, "i²c")
	if m := aiPinPairRe.FindStringSubmatch(text); len(m) > 2 {
		scl = strings.ToUpper(m[1])
		sda = strings.ToUpper(m[2])
		requested = true
	} else {
		if m := aiPinSCLNamedRe.FindStringSubmatch(text); len(m) > 1 {
			scl = strings.ToUpper(m[1])
			requested = true
		}
		if m := aiPinSDANamedRe.FindStringSubmatch(text); len(m) > 1 {
			sda = strings.ToUpper(m[1])
			requested = true
		}
	}
	if !isI2C && scl == "" && sda == "" {
		return "", "", false
	}
	hasIntent := strings.ContainsAny(text, "改换接用设调") || strings.Contains(text, "->") ||
		strings.Contains(text, "→") || strings.Contains(text, "=") || strings.Contains(text, ":") || strings.Contains(text, "：")
	if isI2C && !hasIntent && scl == "" && sda == "" {
		return "", "", false
	}
	if scl == "" || sda == "" {
		tokens := aiPinTokenRe.FindAllString(text, -1)
		seen := map[string]bool{}
		uniq := make([]string, 0, len(tokens))
		for _, t := range tokens {
			t = strings.ToUpper(strings.TrimSpace(t))
			if t != "" && !seen[t] {
				seen[t] = true
				uniq = append(uniq, t)
			}
		}
		if scl == "" {
			for _, t := range uniq {
				if t != sda {
					scl = t
					break
				}
			}
		}
		if sda == "" {
			for _, t := range uniq {
				if t != scl {
					sda = t
					break
				}
			}
		}
	}
	if !isI2C && (scl == "" || sda == "") {
		return "", "", false
	}
	if scl == "" && sda == "" {
		return "", "", false
	}
	return scl, sda, true
}

func aiBlockUsesI2CForOLED(b *Block) bool {
	if b == nil {
		return false
	}
	switch b.Type {
	case "i2c.init":
		return true
	case "oled.init":
		iface := strings.TrimSpace(b.Params["interface"])
		return iface == "" || strings.EqualFold(iface, "I2C") || strings.Contains(strings.ToUpper(iface), "I2C")
	case "component.init":
		cid, _ := blockComponentIdentity(b)
		if cid != "oled" {
			return false
		}
		return !strings.Contains(strings.ToUpper(b.Params["bus"]), "SPI")
	default:
		return false
	}
}

// aiApplyI2CPinChange updates every real I2C/OLED-I2C init block so the
// project model, generated code, and operation history stay consistent.
func aiApplyI2CPinChange(p *Project, text string) (applied bool, summary string, err error) {
	if p == nil {
		return false, "", nil
	}
	scl, sda, requested := aiExtractI2CPinChange(text)
	if !requested {
		return false, "", nil
	}
	if scl == "" || sda == "" {
		return false, "", fmt.Errorf("需要同时指定 SCL 和 SDA 两个引脚（例如 I2C改PA6PA7）")
	}
	chip := lookupChip(p.Chip)
	if chip != nil {
		if !chip.HasPin(scl) {
			return false, "", fmt.Errorf("芯片 %s 没有引脚 %s", chip.Name, scl)
		}
		if !chip.HasPin(sda) {
			return false, "", fmt.Errorf("芯片 %s 没有引脚 %s", chip.Name, sda)
		}
	}
	matched := 0
	changed := 0
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			if !aiBlockUsesI2CForOLED(b) {
				continue
			}
			matched++
			curSCL := strings.TrimSpace(b.Params["scl"])
			curSDA := strings.TrimSpace(b.Params["sda"])
			if curSCL == "" {
				curSCL = "PB6"
			}
			if curSDA == "" {
				curSDA = "PB7"
			}
			if strings.EqualFold(curSCL, scl) && strings.EqualFold(curSDA, sda) {
				continue
			}
			b.Params["scl"] = scl
			b.Params["sda"] = sda
			NormalizeBlockParams(b, chip, p, r)
			changed++
		}
	}
	if matched == 0 {
		return false, "", fmt.Errorf("当前工程没有 i2c.init 或 OLED(I2C) 初始化积木，无法修改引脚")
	}
	if changed == 0 {
		return false, fmt.Sprintf("当前 I2C 引脚已是 SCL=%s，SDA=%s", scl, sda), nil
	}
	return true, fmt.Sprintf("修改 I2C 引脚：SCL=%s，SDA=%s（%d 个初始化块）", scl, sda, changed), nil
}

func aiCanonicalParamKey(k string) string {
	k = strings.TrimSpace(k)
	if k == "" {
		return k
	}
	low := strings.ToLower(k)
	low = strings.ReplaceAll(low, " ", "")
	low = strings.ReplaceAll(low, "-", "_")
	aliases := map[string]string{
		"scl_pin": "scl", "sclpin": "scl", "scl引脚": "scl", "i2c_scl": "scl",
		"sda_pin": "sda", "sdapin": "sda", "sda引脚": "sda", "i2c_sda": "sda",
		"sck_pin": "sck", "sckpin": "sck", "sclk_pin": "sck",
		"mosi_pin": "mosi", "mosipin": "mosi",
		"miso_pin": "miso", "misopin": "miso",
		"cs_pin": "cs", "cspin": "cs", "nss": "cs", "nss_pin": "cs",
		"irq_pin": "irq", "rst_pin": "rst", "rst_n_pin": "rst_n", "reset": "rst_n",
		"tx_pin": "tx", "rx_pin": "rx",
	}
	if v, ok := aliases[low]; ok {
		return v
	}
	return k
}

func aiLooksLikePinParamKey(k string) bool {
	low := strings.ToLower(k)
	return strings.Contains(low, "pin") || strings.Contains(low, "scl") || strings.Contains(low, "sda") ||
		strings.Contains(low, "sck") || strings.Contains(low, "mosi") || strings.Contains(low, "miso") ||
		strings.Contains(low, "cs") || strings.Contains(low, "引脚")
}

func aiReplyClaimsActualModification(reply string) bool {
	s := strings.TrimSpace(reply)
	if s == "" {
		return false
	}
	for _, phrase := range []string{
		"已把", "已将", "已修改", "已改为", "已改成", "已更新", "已调整", "已设置",
		"修改成功", "已完成修改", "已为你修改", "已经修改", "已经改",
	} {
		if strings.Contains(s, phrase) {
			return true
		}
	}
	return false
}

func historyNodeCopyText(n HistoryNode) string {
	var b strings.Builder
	b.WriteString(historyKindLabel(n.Kind))
	if strings.TrimSpace(n.Label) != "" {
		b.WriteString("：")
		b.WriteString(n.Label)
	}
	if strings.TrimSpace(n.At) != "" {
		b.WriteString("\n时间：")
		b.WriteString(n.At)
	}
	if strings.TrimSpace(n.Detail) != "" {
		b.WriteString("\n详情：\n")
		b.WriteString(n.Detail)
	}
	return strings.TrimSpace(b.String())
}