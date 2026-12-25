package mailbox

import (
	"path/filepath"
	"testing"
	"time"

	"icloud-privacy-mail-v2/internal/config"
	"icloud-privacy-mail-v2/internal/domain"
	"icloud-privacy-mail-v2/internal/store"
)

func TestCachedCodeOnlyReturnsMessagesAfterLastServedMessage(t *testing.T) {
	state, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("创建测试数据库失败：%v", err)
	}
	defer state.Close()
	mailbox, _, err := state.UpsertMailboxFromRemote("account_fixture", domain.RemoteMailbox{Email: "code-order@icloud.com", IsActive: true}, "")
	if err != nil {
		t.Fatalf("创建测试邮箱失败：%v", err)
	}
	now := time.Now().Add(-time.Minute)
	if _, err := state.ApplyMailboxSyncBatch([]store.MailboxSyncUpdate{{MailboxID: mailbox.ID, Messages: []store.MailboxSyncMessage{
		{RemoteID: "imap:1", Source: "imap", Subject: "OpenAI 验证码 111111", Body: "验证码 111111", ReceivedAt: now},
		{RemoteID: "imap:2", Source: "imap", Subject: "OpenAI 验证码 222222", Body: "验证码 222222", ReceivedAt: now.Add(time.Second)},
	}}}); err != nil {
		t.Fatalf("保存测试邮件失败：%v", err)
	}
	service := NewService(config.Default(), state)

	first, found, err := service.CachedCodeWithQuery(mailbox.ID, CodeQuery{Keyword: "OpenAI", MarkAsServed: true})
	if err != nil || !found || first.Code != "222222" {
		t.Fatalf("首次取码结果不正确：result=%+v found=%t err=%v", first, found, err)
	}
	updated, _ := state.FindMailboxByID(mailbox.ID)
	second, found, err := service.CachedCodeWithQuery(mailbox.ID, CodeQuery{Keyword: "OpenAI", SkipMessageID: updated.LastCodeMessageID, MarkAsServed: true})
	if err != nil || found {
		t.Fatalf("没有新邮件时不应重新返回旧验证码：result=%+v found=%t err=%v", second, found, err)
	}

	if _, err := state.ApplyMailboxSyncBatch([]store.MailboxSyncUpdate{{MailboxID: mailbox.ID, Messages: []store.MailboxSyncMessage{{
		RemoteID: "imap:3", Source: "imap", Subject: "OpenAI 验证码 333333", Body: "验证码 333333", ReceivedAt: now.Add(2 * time.Second),
	}}}}); err != nil {
		t.Fatalf("保存新验证码邮件失败：%v", err)
	}
	third, found, err := service.CachedCodeWithQuery(mailbox.ID, CodeQuery{Keyword: "OpenAI", SkipMessageID: updated.LastCodeMessageID, MarkAsServed: true})
	if err != nil || !found || third.Code != "333333" {
		t.Fatalf("新验证码邮件没有被返回：result=%+v found=%t err=%v", third, found, err)
	}
}

// 新鲜度窗口的参照时刻必须是「请求发起那一刻」，不能是「同步终于结束后的那一刻」。
// 一次补同步可能要花好几分钟（这个邮箱刚补了 1700 多封历史邮件，花了 5 分 15 秒），
// 而窗口如果按 sync 结束后的 now 算，一封在请求之前刚到、仍在 15 分钟有效期内的
// 验证码邮件，就会被这段等待时间自己挤出 5 分钟窗口——用户等了几分钟，只等到
// 一句「暂未收到验证码」。CodeQuery.FreshAt 就是那个固定的参照点。
func TestCachedCodeFreshnessWindowIsAnchoredToTheQueryTime(t *testing.T) {
	state, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("创建测试数据库失败：%v", err)
	}
	defer state.Close()
	mailbox, _, err := state.UpsertMailboxFromRemote("account_fixture", domain.RemoteMailbox{Email: "anchor@icloud.com", IsActive: true}, "")
	if err != nil {
		t.Fatalf("创建测试邮箱失败：%v", err)
	}
	receivedAt := time.Now().Add(-6 * time.Minute)
	if _, err := state.ApplyMailboxSyncBatch([]store.MailboxSyncUpdate{{MailboxID: mailbox.ID, Messages: []store.MailboxSyncMessage{{
		RemoteID: "imap:1", Source: "imap", Subject: "OpenAI 验证码 696762", Body: "验证码是： 696762", ReceivedAt: receivedAt,
	}}}}); err != nil {
		t.Fatalf("保存测试邮件失败：%v", err)
	}
	service := NewService(config.Default(), state)

	// 零值 FreshAt：参照系是「现在」，6 分钟前的码在 5 分钟窗口之外。
	if result, found, err := service.CachedCodeWithQuery(mailbox.ID, CodeQuery{Keyword: "OpenAI"}); err != nil || found {
		t.Fatalf("以现在为参照时，6 分钟前的码应在窗口外：result=%+v found=%t err=%v", result, found, err)
	}
	// 参照时刻固定在「3 分钟前发起请求」：截止点 = 3 分钟前 - 5 分钟 = 8 分钟前，
	// 这封 6 分钟前到的邮件落回窗口内——这正是补同步耗时 5 分 15 秒的那个场景。
	result, found, err := service.CachedCodeWithQuery(mailbox.ID, CodeQuery{Keyword: "OpenAI", FreshAt: receivedAt.Add(3 * time.Minute)})
	if err != nil || !found || result.Code != "696762" {
		t.Fatalf("以请求发起时刻为参照应取到 696762：result=%+v found=%t err=%v", result, found, err)
	}
	// 反方向：参照时刻更晚时它又该被排除——窗口不是永不过期。
	if _, found, err := service.CachedCodeWithQuery(mailbox.ID, CodeQuery{Keyword: "OpenAI", FreshAt: receivedAt.Add(10 * time.Minute)}); err != nil || found {
		t.Fatalf("参照时刻在邮件到达很久之后时应排除这封码：found=%t err=%v", found, err)
	}
}

// 真实邮件（星驰API公益站）走完整的 findCode 路径：地址里的 202440 不能再被当成码。
func TestCachedCodeTakesTheRealCodeNotTheAddressDigits(t *testing.T) {
	state, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("创建测试数据库失败：%v", err)
	}
	defer state.Close()
	mailbox, _, err := state.UpsertMailboxFromRemote("account_fixture", domain.RemoteMailbox{Email: "matrix202440@gmail.com", IsActive: true}, "")
	if err != nil {
		t.Fatalf("创建测试邮箱失败：%v", err)
	}
	if _, err := state.ApplyMailboxSyncBatch([]store.MailboxSyncUpdate{{MailboxID: mailbox.ID, Messages: []store.MailboxSyncMessage{{
		RemoteID: "imap:1", Source: "imap",
		Subject:    "[星驰API公益站] 邮箱验证码",
		Body:       "body { margin: 0; padding: 24px; } 邮箱验证码 matrix202440，您好： 您的验证码是： 696762 验证码将在 15 分钟后失效。",
		ReceivedAt: time.Now().Add(-time.Minute),
	}}}}); err != nil {
		t.Fatalf("保存测试邮件失败：%v", err)
	}
	service := NewService(config.Default(), state)
	result, found, err := service.CachedCodeWithQuery(mailbox.ID, CodeQuery{Keyword: "OpenAI"})
	if err != nil || !found {
		t.Fatalf("应取到验证码：found=%t err=%v", found, err)
	}
	if result.Code != "696762" {
		t.Fatalf("应取到邮件里真正的 696762，实际 %q（地址里的 202440 不是码）", result.Code)
	}
}
