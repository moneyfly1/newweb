package services

import (
	"encoding/base64"
	"strings"
	"testing"

	"cboard/v2/internal/models"
)

// 真机事故（0.0.6）的原始脏值：上游把整串节点信息塞进了 vless 的 encryption。
// 面板当年照抄 → mihomo `parse config: proxy 285: invalid vless encryption value`
// → 整个内核起不来，361 个节点全部不可用。
const brokenVlessEncryption = "172.104.20.157;6443;jcytsbn.southbyte.xyz;5;5;/xg7+G7S2Tw3Ad1T0lFoCjJ+;false"

// 用 URL 编码把分号等字符塞进 query（上游真实形态）。
func brokenVlessLink() string {
	uuid := "d4dac2d6-b648-46a1-b6d8-bf45d6377268"
	enc := strings.ReplaceAll(brokenVlessEncryption, ";", "%3B")
	enc = strings.ReplaceAll(enc, "/", "%2F")
	enc = strings.ReplaceAll(enc, "+", "%2B")
	return "vless://" + uuid + "@172.104.20.157:2445?encryption=" + enc +
		"&security=tls&sni=www.bing.com&type=tcp&flow=xtls-rprx-vision&fp=firefox#FastStunnel-%E7%BE%8E%E5%9B%BD"
}

func goodVlessLink() string {
	return "vless://22222222-2222-2222-2222-222222222222@node.example.com:443" +
		"?encryption=none&security=tls&sni=node.example.com&type=ws&path=%2Fvless#VLESS-OK"
}

func TestIsValidVlessEncryption(t *testing.T) {
	valid := []string{
		"",
		"none",
		"  none  ",
		"mlkem768x25519plus.native.1rtt.pubkey",
		"mlkem768x25519plus.xorpub.0rtt.pubkey",
		"mlkem768x25519plus.random.1rtt.pubkey",
	}
	for _, v := range valid {
		if !IsValidVlessEncryption(v) {
			t.Errorf("应当合法却判为非法: %q", v)
		}
	}
	invalid := []string{
		brokenVlessEncryption,
		"NONE", // 内核是小写精确匹配
		"none.extra",
		"aes-128-gcm",
		"mlkem768x25519plus.bogus.1rtt.key",
		"mlkem768x25519plus.native",
		"mlkem768x25519plus.native.3rtt.key",
	}
	for _, v := range invalid {
		if IsValidVlessEncryption(v) {
			t.Errorf("应当非法却判为合法: %q", v)
		}
	}
}

func TestValidateNodeSpecRejectsBrokenVlessEncryption(t *testing.T) {
	err := ValidateNodeSpec("vless", brokenVlessLink())
	if err == nil {
		t.Fatal("脏 encryption 必须被拒绝")
	}
	if !strings.Contains(err.Error(), "invalid vless encryption") {
		t.Fatalf("原因要能说清（含 invalid vless encryption），实际: %v", err)
	}
	// 合法的不能误杀
	if err := ValidateNodeSpec("vless", goodVlessLink()); err != nil {
		t.Fatalf("合法 vless 被误杀: %v", err)
	}
}

func TestValidateProxySpecChecksRequiredFields(t *testing.T) {
	cases := []struct {
		name  string
		proxy map[string]interface{}
		ok    bool
	}{
		{"正常 ss", map[string]interface{}{"name": "a", "type": "ss", "server": "1.1.1.1", "port": 443, "cipher": "aes-128-gcm", "password": "p"}, true},
		{"ss 缺密码", map[string]interface{}{"name": "a", "type": "ss", "server": "1.1.1.1", "port": 443, "cipher": "aes-128-gcm"}, false},
		{"缺 server", map[string]interface{}{"name": "a", "type": "vless", "port": 443, "uuid": "u"}, false},
		{"端口越界", map[string]interface{}{"name": "a", "type": "vless", "server": "1.1.1.1", "port": 70000, "uuid": "u"}, false},
		{"vless 缺 uuid", map[string]interface{}{"name": "a", "type": "vless", "server": "1.1.1.1", "port": 443}, false},
		{"vless 脏 encryption", map[string]interface{}{"name": "a", "type": "vless", "server": "1.1.1.1", "port": 443, "uuid": "u", "encryption": brokenVlessEncryption}, false},
		{"vless encryption=none", map[string]interface{}{"name": "a", "type": "vless", "server": "1.1.1.1", "port": 443, "uuid": "u", "encryption": "none"}, true},
		{"vmess 缺 uuid", map[string]interface{}{"name": "a", "type": "vmess", "server": "1.1.1.1", "port": 443}, false},
		{"trojan 缺 password", map[string]interface{}{"name": "a", "type": "trojan", "server": "1.1.1.1", "port": 443}, false},
		{"REALITY short-id 非法", map[string]interface{}{
			"name": "a", "type": "vless", "server": "1.1.1.1", "port": 443, "uuid": "u",
			"reality-opts": map[string]interface{}{"public-key": "k", "short-id": "zzzzzzzz"},
		}, false},
	}
	for _, c := range cases {
		err := ValidateProxySpec(c.proxy)
		if c.ok && err != nil {
			t.Errorf("%s: 不该被剔除，实际 %v", c.name, err)
		}
		if !c.ok && err == nil {
			t.Errorf("%s: 应当被剔除", c.name)
		}
	}
}

func mixedNodesWithBroken() []models.Node {
	return []models.Node{
		testNode("VLESS 正常", "vless", goodVlessLink()),
		testNode("FastStunnel-美国 纽瓦克", "vless", brokenVlessLink()),
	}
}

func TestClashYamlDropsBrokenNode(t *testing.T) {
	out := GenerateClashYAMLWithDomain(mixedNodesWithBroken(), "", "")
	if strings.Contains(out, "FastStunnel") {
		t.Fatal("不合规节点必须从 Clash 订阅里剔除")
	}
	if !strings.Contains(out, "VLESS 正常") {
		t.Fatal("合规节点必须保留")
	}
	// 下发的 YAML 里绝不能出现脏 encryption 值
	if strings.Contains(out, "jcytsbn") {
		t.Fatal("脏 encryption 值不能出现在订阅里")
	}
}

func TestStashYamlDropsBrokenNode(t *testing.T) {
	out := GenerateStashYAMLWithDomain(mixedNodesWithBroken(), "", "")
	if strings.Contains(out, "FastStunnel") || strings.Contains(out, "jcytsbn") {
		t.Fatal("不合规节点必须从 Stash 订阅里剔除")
	}
	if !strings.Contains(out, "VLESS 正常") {
		t.Fatal("合规节点必须保留")
	}
}

func TestBase64FormatDropsBrokenNode(t *testing.T) {
	out := GenerateUniversalBase64(mixedNodesWithBroken())
	raw, err := base64.StdEncoding.DecodeString(out)
	if err != nil {
		t.Fatalf("base64 解码失败: %v", err)
	}
	text := string(raw)
	if strings.Contains(text, "jcytsbn") || strings.Contains(text, "172.104.20.157") {
		t.Fatal("base64（Shadowrocket/v2ray）格式也必须剔除不合规节点")
	}
	if !strings.Contains(text, "node.example.com") {
		t.Fatal("合规节点必须保留")
	}
}

func TestOtherFormatsDropBrokenNode(t *testing.T) {
	nodes := mixedNodesWithBroken()
	outputs := map[string]string{
		"surge":       GenerateSurgeConfig(nodes, "Mclash"),
		"quantumultx": GenerateQuantumultXConfig(nodes),
		"loon":        GenerateLoonConfig(nodes, "Mclash"),
		"sing-box":    GenerateSingBoxConfig(nodes),
	}
	for name, out := range outputs {
		if strings.Contains(out, "jcytsbn") {
			t.Errorf("%s 订阅里出现了脏 encryption 值", name)
		}
		if strings.Contains(out, "FastStunnel") {
			t.Errorf("%s 订阅里出现了不合规节点", name)
		}
	}
}

func TestParseSubscriptionDropsBrokenClashNode(t *testing.T) {
	// 上游 Clash 订阅：一条 encryption 脏的 vless + 一条正常的
	yaml := `proxies:
  - name: "坏节点"
    type: vless
    server: 172.104.20.157
    port: 2445
    uuid: d4dac2d6-b648-46a1-b6d8-bf45d6377268
    encryption: "` + brokenVlessEncryption + `"
  - name: "好节点"
    type: vless
    server: node.example.com
    port: 443
    uuid: 22222222-2222-2222-2222-222222222222
    encryption: none
`
	nodes, err := ParseSubscriptionContent(yaml)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	for _, n := range nodes {
		if strings.Contains(n.Name, "坏节点") {
			t.Fatal("不合规节点不能入库")
		}
	}
	if len(nodes) != 1 || nodes[0].Name != "好节点" {
		t.Fatalf("应当只留下好节点，实际: %+v", nodes)
	}
}

func TestParseTextLinksDropsBrokenLink(t *testing.T) {
	content := goodVlessLink() + "\n" + brokenVlessLink() + "\n"
	nodes, err := ParseSubscriptionContent(content)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("应当只留 1 个合规节点，实际 %d 个", len(nodes))
	}
	if strings.Contains(*nodes[0].Config, "jcytsbn") {
		t.Fatal("脏链接不能入库")
	}
}

func TestVlessLinkToClashMapRejectsBrokenEncryption(t *testing.T) {
	if _, err := VlessLinkToClashMap(brokenVlessLink(), "x"); err == nil {
		t.Fatal("直接解析也必须报错（不能把脏值原样带进 map）")
	}
	m, err := VlessLinkToClashMap(goodVlessLink(), "x")
	if err != nil {
		t.Fatalf("合法链接解析失败: %v", err)
	}
	if _, ok := m["encryption"]; ok {
		t.Fatal("encryption=none 不应该写进 map（显得像需要特殊加密）")
	}
}
