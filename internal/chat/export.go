package chat

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// Snapshot captures the currently retained events for one explicitly selected
// source. The browser export never reads a provider payload or token.
func (b *Buffer) Snapshot(platform string) []Event {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.expireLocked(time.Now())
	out := make([]Event, 0)
	for i := 0; i < b.size; i++ {
		e := b.ring[(b.first+i)%Limit]
		if e.Platform == platform && e.Kind != "redacted" {
			e.MixSession = "" // Session-only display capability does not belong in exports.
			e.Icons = nil
			out = append(out, e)
		}
	}
	return out
}
func literalCell(s string) string {
	trim := strings.TrimSpace(s)
	if strings.HasPrefix(s, "\t") || strings.HasPrefix(s, "\r") || (trim != "" && strings.ContainsRune("=+-@", rune(trim[0]))) {
		return "'" + s
	}
	return s
}
func WriteExport(w io.Writer, format string, events []Event) error {
	switch format {
	case "json":
		return json.NewEncoder(w).Encode(events)
	case "csv":
		c := csv.NewWriter(w)
		c.UseCRLF = true
		if err := c.Write([]string{"platform", "room", "eventID", "kind", "receivedAt", "author", "text", "amount", "currency", "sourceUnits", "relatedID", "protocol", "badges", "emotes"}); err != nil {
			return err
		}
		for _, e := range events {
			amount, currency := "", ""
			if e.Amount != nil {
				amount = e.Amount.Decimal
				currency = e.Amount.Currency
			}
			row := []string{e.Platform, e.RoomID, e.EventID, e.Kind, e.ReceivedAt.Format(time.RFC3339Nano), e.AuthorName, e.Text, amount, currency, e.SourceUnits, e.RelatedID, e.Protocol, e.Badges, e.Emotes}
			for i, v := range row {
				row[i] = literalCell(v)
			}
			if err := c.Write(row); err != nil {
				return err
			}
		}
		c.Flush()
		return c.Error()
	case "txt":
		for _, e := range events {
			info := []string{e.Protocol, e.Kind, e.Badges, e.Emotes, e.SourceUnits}
			if e.Amount != nil {
				info = append(info, e.Amount.Decimal+" "+e.Amount.Currency)
			}
			if _, err := fmt.Fprintf(w, "%s [%s/%s] %s　%s　%s\n", e.ReceivedAt.Format(time.RFC3339), e.Platform, e.RoomID, e.AuthorName, e.Text, strings.TrimSpace(strings.Join(info, " "))); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("未知导出格式")
}
