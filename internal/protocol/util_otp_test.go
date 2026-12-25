package protocol

import "testing"

// 真实邮件（星驰API公益站，2026-12-26 02:22 那封）的正文形状：
//
//	主题: [星驰API公益站] 邮箱验证码
//	正文: <CSS> 邮箱验证码 matrix202440，您好： 您的验证码是： 696762 验证码将在 15 分钟后失效。
//
// 旧的上下文正则会先撞上「验证码 matrix202440」，把地址里的 202440 当成验证码，
// 而真正的 696762 在数字边界上是一个独立的词，旧代码根本没机会看到它。
func TestExtractOTPDigitRunInsideAnAddressIsNotACode(t *testing.T) {
	text := "邮箱验证码 matrix202440，您好： 您的验证码是： 696762 验证码将在 15 分钟后失效。"
	if got := ExtractOTP(text); got != "696762" {
		t.Fatalf("应从「您的验证码是：696762」取到 696762，实际 %q（地址里的 202440 不是码）", got)
	}
}

// 与 line/邮箱的真实拼接方式一致：service.findCode 传的是 subject + "\n" + body，
// body 前面还有一整段 CSS（里面同样散着 0、24、640 等数字）。
func TestExtractOTPSurvivesTheFullXingChiMailShape(t *testing.T) {
	subject := "[星驰API公益站] 邮箱验证码"
	body := "body { margin: 0; padding: 24px; background: #f4f4f5; } .container { max-width: 640px; } " +
		".header h1 { font-size: 24px; line-height: 1.25; } .content { padding: 32px; font-size: 15px; } " +
		".muted { font-size: 13px; } .footer { padding: 18px 32px; font-size: 12px; } " +
		"邮箱验证码 matrix202440，您好： 您的验证码是： 696762 验证码将在 15 分钟后失效。 " +
		"如果不是您本人操作，请忽略此邮件。 This email was sent by 星驰API公益站. Please do not reply directly."
	if got := ExtractOTP(subject + "\n" + body); got != "696762" {
		t.Fatalf("应取到 696762，实际 %q", got)
	}
}

// 上下文里命中的数字串，只要前面或后面紧挨着 ASCII 字母/数字，就是更长标识符
// 的一段（邮箱地址、订单号、token），不能当验证码。
func TestExtractOTPSkipsDigitsThatArePartOfALongerToken(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{"前面的字母", "verification code is abc123456", ""},
		{"后面的字母", "验证码 123456x 无效", ""},
		{"夹在字母数字中间", "您的验证码是 ax998877b，请查收", ""},
		{"孤立数字仍然要取到", "您的验证码是： 483920", "483920"},
		{"英文句子里孤立数字", "Your verification code is 483920.", "483920"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractOTP(tc.text); got != tc.want {
				t.Fatalf("ExtractOTP(%q) = %q，期望 %q", tc.text, got, tc.want)
			}
		})
	}
}

// 上下文命中被跳过后，纯文本兜底（独立的 6 位数字 \b 边界）仍然要工作——
// 这条是上两条的对偶：收紧边界不能把真实取码一起废掉。
func TestExtractOTPPlainFallbackStillFindsAStandaloneCode(t *testing.T) {
	if got := ExtractOTP("邮箱验证码 matrix202440，您好：\n696762"); got != "696762" {
		t.Fatalf("上下文命中被跳过后，兜底应取到 696762，实际 %q", got)
	}
}
