package daemon

import (
	"encoding/json"
	"fmt"

	"hyla/internal/proto"
)

func (d *Daemon) callOrchestration(c *controlConn, method string, raw json.RawMessage) (any, error, bool) {
	switch method {
	case "context.set":
		var p proto.ContextSetParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.contextSet(p)
		return res, err, true

	case "context.list":
		var p proto.ContextListParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.contextList(p)
		return res, err, true

	case "context.remove":
		var p proto.ContextRemoveParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return true, d.contextRemove(p), true

	case "context.clear":
		var p proto.ContextClearParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return true, d.contextClear(p), true

	case "context.config":
		var p proto.ContextConfigParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.contextConfig(p)
		return res, err, true

	case "context.delta":
		var p proto.ContextDeltaParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.contextDelta(p)
		return res, err, true

	case "swarm.init":
		var p proto.SwarmInitParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.swarmInit(p)
		return res, err, true

	case "swarm.add":
		var p proto.SwarmAddParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.swarmAdd(p)
		return res, err, true

	case "swarm.post":
		var p proto.SwarmPostParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.swarmPost(p)
		return res, err, true

	case "swarm.board":
		var p proto.SwarmBoardParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.swarmBoard(p)
		return res, err, true

	case "swarm.wait":
		var p proto.SwarmWaitParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.swarmWait(c, p)
		return res, err, true

	case "swarm.status":
		var p proto.SwarmStatusParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.swarmStatus(p)
		return res, err, true

	case "swarm.list":
		var p proto.SwarmListParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return d.swarmList(p), nil, true

	case "swarm.title":
		var p proto.SwarmTitleParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.swarmTitle(p)
		return res, err, true

	case "swarm.kill":
		var p proto.SwarmKillParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.swarmKill(p)
		return res, err, true

	case "swarm.done":
		var p proto.SwarmDoneParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.swarmDone(p)
		return res, err, true

	case "swarm.close":
		var p proto.SwarmCloseParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.swarmClose(p)
		return res, err, true

	case "swarm.overview":
		var p proto.SwarmOverviewParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.swarmOverview(p)
		return res, err, true

	case "arena.start":
		var p proto.ArenaStartParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.arenaStart(p)
		return res, err, true

	case "arena.list":
		return d.arenaList(), nil, true

	case "arena.status":
		var p proto.ArenaStatusParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.arenaStatus(p.ID)
		return res, err, true

	case "arena.test":
		var p proto.ArenaTestParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.arenaTest(p)
		return res, err, true

	case "arena.pick":
		var p proto.ArenaPickParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.arenaPick(p)
		return res, err, true

	case "arena.close":
		var p proto.ArenaCloseParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return true, d.arenaClose(p), true

	case "arena.combine":
		var p proto.ArenaCombineParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.arenaCombine(p)
		return res, err, true

	case "mq.add":
		var p proto.MergeQueueAddParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.mqAdd(p)
		return res, err, true

	case "mq.list":
		var p proto.MergeQueueListParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return d.mqList(p), nil, true

	case "mq.run":
		var p proto.MergeQueueRunParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.mqRun(c, p)
		return res, err, true

	case "mq.approve":
		var p proto.MergeQueueLaneParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.mqApprove(p.ID)
		return res, err, true

	case "mq.reject":
		var p proto.MergeQueueLaneParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.mqReject(p.ID, p.Reason)
		return res, err, true

	case "mq.remove":
		var p proto.MergeQueueLaneParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return true, d.mqRemove(p.ID), true

	case "mq.clear":
		var p proto.MergeQueueListParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return d.mqClear(p.Repo), nil, true

	case "claim.add":
		var p proto.PathClaimParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.claimAdd(p)
		return res, err, true

	case "claim.release":
		var p proto.PathClaimReleaseParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return true, d.claimRelease(p.ID), true

	case "claim.list":
		var p proto.PathClaimListParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return d.claimList(p.Repo), nil, true

	case "claim.check":
		var p proto.PathClaimCheckParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return d.claimCheck(p), nil, true

	case "clash.check":
		var p proto.ClashCheckParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.clashCheck(p)
		return res, err, true

	case "rule.add":
		var p proto.RuleAddParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.ruleAdd(p)
		return res, err, true

	case "factory.start", "dream.start":
		var p proto.FactoryStartParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		p.Dream = method == "dream.start"
		res, err := d.factoryStart(p)
		return res, err, true

	case "factory.list":
		return d.factoryList(), nil, true

	case "factory.status":
		var p proto.FactoryStatusParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.factoryStatus(p.ID)
		return res, err, true

	case "factory.stop":
		var p proto.FactoryStopParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return true, d.factoryStop(p.ID), true

	case "dream.replay":
		var p proto.DreamReplayParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.dreamReplay(p)
		return res, err, true

	case "factory.digest":
		var p proto.FactoryDigestParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.factoryDigest(p)
		return res, err, true

	case "agent.background":
		var p proto.BackgroundParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return true, d.runBackground(p), true

	case "agent.send":
		var p proto.InputParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		// The line as the client sends it, which a permission's answer is.
		return true, d.backgroundWrite(p, raw), true

	case "agent.output":
		var p proto.OutputParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.backgroundOutput(p)
		return res, err, true

	case "session.setBackground":
		var p proto.SessionParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		d.mu.Lock()
		ok := d.findSessionLocked(p.ID) != nil
		d.mu.Unlock()
		if !ok {
			return nil, fmt.Errorf("no session %s", p.ID), true
		}
		return true, d.setBackground(p.ID), true

	case "agent.stop":
		var p proto.SessionParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if err := d.stopBackground(p.ID); err != nil {
			return nil, err, true
		}
		return true, nil, true

	case "session.hasBackground":
		var p proto.SessionParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		bg, _ := d.backgroundOf(p.ID)
		return bg != nil, nil, true
	}
	return nil, nil, false
}
