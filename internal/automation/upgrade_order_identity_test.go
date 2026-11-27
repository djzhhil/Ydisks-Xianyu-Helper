package automation

import "testing"

// TestUpgradeUpdateKeyPreservesBothLayouts 使用合成业务键验证正式版布局与生产历史标识可以共存；t 只记录非敏感解析结果。
func TestUpgradeUpdateKeyPreservesBothLayouts(t *testing.T) {
	// scenario 保存历史会话键、订单在前阶段键与无订单事件码的预期标识。
	for _, scenario := range []struct {
		// key 是合成平台业务键，不包含凭证或真实订单。
		key string
		// chat、order 是对应布局允许交给现有业务链路的标识。
		chat, order string
	}{
		{"chat:legacy-order", "chat", "legacy-order"},
		{"chat:o1", "chat", "o1"},
		{"chat:1234567890123", "chat", "1234567890123"},
		{"1234567890123:18:fixture:completed", "", "1234567890123"},
		{"chat:18", "", ""},
		{"chat:000000018", "", ""},
		{"invalid", "", ""},
	} {
		// chat、order 是统一解析函数的结果；不从业务阶段码推断不存在的订单。
		chat, order := parseUpdateKey(scenario.key)
		if chat != scenario.chat || order != scenario.order {
			t.Fatalf("key=%q chat=%q order=%q", scenario.key, chat, order)
		}
	}
}
