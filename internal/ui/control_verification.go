package ui

import (
	"fmt"
	"strings"

	"s7-ai-studio/internal/service"
)

func verificationText(r *service.ControlVerification) string {
	var b strings.Builder
	fmt.Fprintf(&b,"控制验证 %s · %s\n原值：%s → 目标：%s",r.State,r.Address,r.Original,r.Target)
	for _, s := range r.Samples {
		status := "一致"
		if s.Error != "" { status = s.Error } else if !s.Matches { status = "不一致" }
		fmt.Fprintf(&b,"\n%d ms：%s · %s",s.Offset.Milliseconds(),s.Value,status)
	}
	if r.Detail != "" { b.WriteString("\n"+r.Detail) }
	return b.String()
}
