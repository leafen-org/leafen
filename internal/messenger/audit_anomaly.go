package messenger

import (
	"context"
	"encoding/json"
	"net/netip"
	"strconv"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// An organization's audit anomaly allow list, as Slack's
// admin.audit.anomaly.allow.getItem and updateItem keep it: the IPv4
// networks (CIDR) and autonomous system numbers whose requests its anomaly
// events leave out. Its owners and administrators read it and write it, each
// write in place of the whole list.

func (w *web) registerAnomalyAllow(api *slackapi.API) {
	api.Handle("admin.audit.anomaly.allow.getItem", reading(w.anomalyAllowGet))
	api.Handle("admin.audit.anomaly.allow.updateItem", changing(w.anomalyAllowSet))
}

type anomalyAllow struct {
	CIDR []string `json:"trusted_cidr"`
	ASNs []int64  `json:"trusted_asns"`
}

func (w *web) anomalyAdmin(ctx context.Context, call *slackapi.Call) (caller, error) {
	me, err := w.adminOf(ctx, call)
	if refusal, ok := err.(*slackapi.Error); ok && refusal.Code == "not_an_admin" {
		return me, slackapi.Refuse("insufficient_permissions")
	}
	return me, err
}

func (w *web) anomalyAllowGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.anomalyAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	said, err := me.data.AnomalyAllow(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	list := anomalyAllow{CIDR: []string{}, ASNs: []int64{}}
	if said != "" {
		if err := json.Unmarshal([]byte(said), &list); err != nil {
			return nil, err
		}
	}
	return slackapi.Result{"trusted_cidr": list.CIDR, "trusted_asns": list.ASNs}, nil
}

// anomalyAllowGiven is the allow list a call gives, in place of the whole.
func anomalyAllowGiven(call *slackapi.Call) (anomalyAllow, error) {
	list := anomalyAllow{CIDR: []string{}, ASNs: []int64{}}
	for _, one := range listGiven(call, "trusted_cidr") {
		prefix, err := netip.ParsePrefix(one)
		if err != nil || !prefix.Addr().Is4() {
			return list, slackapi.Refuse("invalid_field_or_data")
		}
		list.CIDR = append(list.CIDR, prefix.String())
	}
	for _, one := range listGiven(call, "trusted_asns") {
		number, err := strconv.ParseInt(one, 10, 64)
		if err != nil || number <= 0 || number > 1<<32-1 {
			return list, slackapi.Refuse("invalid_field_or_data")
		}
		list.ASNs = append(list.ASNs, number)
	}
	return list, nil
}

func (w *web) anomalyAllowSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.anomalyAdmin(ctx, call)
	if err != nil {
		return nil, err
	}
	list, err := anomalyAllowGiven(call)
	if err != nil {
		return nil, err
	}
	kept, err := json.Marshal(list)
	if err != nil {
		return nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.SetAnomalyAllow(me.workspace.Org, string(kept)) }); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

// listGiven is a list a call gives, of words or numbers: in JSON, or parted by
// commas.
func listGiven(call *slackapi.Call, name string) []string {
	given := []any{}
	if ok, err := structured(call, name, &given); err != nil || !ok {
		return listed(call, name)
	}
	list := []string{}
	for _, one := range given {
		switch value := one.(type) {
		case string:
			list = append(list, value)
		case float64:
			list = append(list, strconv.FormatFloat(value, 'f', -1, 64))
		default:
			list = append(list, "?")
		}
	}
	return list
}
