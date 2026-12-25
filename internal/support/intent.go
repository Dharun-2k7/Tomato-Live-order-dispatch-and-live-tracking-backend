package support

import (
	"regexp"
	"strings"
)

// Send only recognized order vocabulary. All identifiers and other free text stay local.
const vocabulary = " where when why how what is are has have did does do was were will can you please tell me my the a an on of for to yet been now still already it food meal order delivery rider driver courier restaurant shop partner payment paid pay money charge charged refund pending confirmed accepted accept received preparing preparation prepared ready cooked done pickup pick picked collect collected up delivered arrived completed assigned found coming moving away time minutes long much left arrive arrival estimate estimated eta location position distance far online offline active inactive tracking track available unreachable status progress update history events timeline happened cancelled canceled cancel cancellation reason late delay delayed delays slow taking longer waiting wait so stuck ages overdue behind speed expected get reach hold holdup "

var words = regexp.MustCompile("[a-z]+")
var sensitive = regexp.MustCompile(`(?i)@|https?://|[0-9]|[._/\\]|\b(token|password|secret|address|ignore|instructions?|prompt|system|sql|delete|drop|override|pretend|admin|jwt|bearer|execute|other|another|modify|change)\b`)

func safeQuestion(q string) string {
	q = strings.TrimSuffix(strings.TrimSpace(q), ".")
	if sensitive.MatchString(q) {
		return ""
	}
	var clean []string
	for _, w := range words.FindAllString(strings.ToLower(q), -1) {
		if strings.Contains(vocabulary, " "+w+" ") {
			clean = append(clean, w)
		}
	}
	return strings.Join(clean, " ")
}

// Local routing also checks that the model's tool is appropriate for a clear intent.
func intent(q string) selection {
	text := " " + strings.ToLower(q) + " "
	has := func(terms ...string) bool {
		for _, term := range terms {
			if strings.Contains(text, " "+term+" ") {
				return true
			}
		}
		return false
	}
	switch {
	case has("payment", "pay", "paid", "charge", "charged", "refund", "money"):
		return selection{statusTool, "payment"}
	case has("cancelled", "canceled", "cancellation"):
		return selection{timelineTool, "cancellation"}
	case has("late", "delay", "delayed", "delays", "longer", "slow", "overdue", "stuck", "ages", "hold", "holdup", "behind", "so long", "still waiting"):
		return selection{delayTool, "delay"}
	case has("timeline", "history", "events", "happened"):
		return selection{timelineTool, "history"}
	case has("offline", "online", "active", "inactive", "unreachable"):
		return selection{locationTool, "offline"}
	case has("assigned", "found", "available"):
		return selection{statusTool, "assignment"}
	case has("picked", "pickup", "pick up", "collected", "collect"):
		return selection{timelineTool, "pickup"}
	case has("delivered", "completed", "arrived"):
		return selection{timelineTool, "delivered"}
	case has("accepted", "accept", "received"):
		return selection{timelineTool, "accepted"}
	case has("ready", "prepared", "cooked", "preparing", "done"):
		return selection{timelineTool, "ready"}
	case has("eta", "estimate", "estimated", "when", "long", "minutes", "arrival", "arrive", "time", "far", "distance", "reach"):
		return selection{locationTool, "eta"}
	case has("rider", "courier", "driver", "partner"):
		return selection{locationTool, "rider"}
	case has("where", "track", "location", "position", "tracking"):
		return selection{locationTool, "where"}
	case has("order", "status", "food", "meal", "delivery", "progress", "update", "restaurant"):
		return selection{statusTool, "status"}
	default:
		return selection{}
	}
}

func relevant(q string) bool {
	if strings.Contains(q, "how long") || strings.Contains(q, "still waiting") {
		return true
	}
	for _, w := range strings.Fields(q) {
		if strings.Contains(" order food meal delivery rider courier driver partner restaurant pickup picked delivered assigned accepted ready payment paid pay charge charged money refund eta delay delayed delays late overdue cancelled canceled cancellation tracking status timeline ", " "+w+" ") {
			return true
		}
	}
	return false
}
