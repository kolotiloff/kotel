'use strict';

// Resolve a single inventory snapshot. The caller owns draft IDs, labels,
// persistence and the DOM. No worker or endpoint is changed by this reader.
window.modelCatalog=(()=>{
  const teamSource=id=>/^ta-[a-f0-9]{32}$/.test(id);
  const sharedModel=nm=>nm.share_scope?(teamSource(nm.computer)?['team','all']:['my_network','all']).includes(nm.share_scope):(nm.shared??nm.shared_with_network);

  // Mirror localagent.IsDustModel for the picker, including older peer catalogues.
  function dustModel(ag,ep){
    const id=(ag?.model||ep?.model||'').trim();
    return /(^|[\/\\])dust-research-v1-(2|4|9)b([._:-](gguf|bf16|f16|fp16|f32|fp32|i?q[0-9][a-z0-9_-]*))*$/i.test(id);
  }
  function draftEndpointVisible(ep){
    return !ep.engine_missing&&(!ep.computer||(sharedModel(ep)&&ep.online!==false));
  }
  function draftRuntime(ep){
    const state=ep?.runtime_state||(ep?.mode==='managed'?ep.state:'');
    // Peers advertise the effective auto_load_blocked flag, including manual mode.
    if(state==='unloaded'&&!ep.auto_load_blocked&&ep.load_policy!=='manual')return 'on_demand';
    return state;
  }

  // Menu order is a presentation choice. Keep custom IDs and saved defaults intact.
  const modelFamilies=['auto','composer','grok','luna','terra','sol','astra','haiku','sonnet','opus','fable','argon','hydrogen','helium','carbon','neon'];
  const effortLevels=['','minimal','low','medium','high','xhigh','max','ultra'];
  const effortRank=id=>effortLevels.indexOf(id.toLowerCase());
  const modelCollator=new Intl.Collator('en',{numeric:true});
  function orderedModels(ids){
    const entries=Array.from(ids,id=>{
      const family=id.split(/[-[]/).find(word=>modelFamilies.includes(word));
      const effort=id.match(/(?:\[effort=|-)(minimal|low|medium|high|xhigh|max|ultra)(?:\]|-fast)?$/);
      const base=(effort?id.slice(0,effort.index):id).replace(/^cursor-/,'').replace(/-fast$/,'');
      return {id,base,family:family?modelFamilies.indexOf(family):modelFamilies.length,effort:effortRank(effort?.[1]||'')};
    });
    return entries.sort((a,b)=>a.family-b.family||modelCollator.compare(a.base,b.base)||
      a.effort-b.effort||modelCollator.compare(a.id,b.id)).map(entry=>entry.id);
  }

  // Model selection has no DOM side effects. Team routes require a deliberate
  // selection and a pinned account must survive a temporary loss of presence.
  function draftModelSelection(models,{current,pinned,savedDefault,preferredTaskModels,preferDirect}){
    // Sending to another member network requires a choice in this draft.
    const personal=models.filter(([key, , , ,local,cloud])=>!teamSource((local||cloud)?.source?.id)&&
      (!key.startsWith('api-openai:')||key===current&&!preferDirect));
    const direct=!preferDirect?personal:personal.filter(option=>!option[4]?.source&&!option[5]);
    const defaults=direct.length?direct:personal;
    const available=defaults.filter(([, ,unavailable])=>!unavailable);
    const providerName=available[0]?.[0].split(':')[0];
    const choices=available.map(([key])=>key).filter(key=>key.startsWith(providerName+':'));
    const preferred=choices.find(key=>key===providerName+':'+preferredTaskModels[providerName])||
      choices.find(key=>/\bmedium\b/.test(key))||choices[0]||'';
    const model=pinned||defaults.some(([key])=>key===current)?current:
      available.some(([key])=>key===savedDefault)?savedDefault:preferred||defaults[0]?.[0]||'';
    const route=available.find(([key])=>key===model)?.[4];
    const initial=route&&!route.api&&!pinned&&(!current||preferDirect)
      ?available.find(item=>item[4]?.key===route.key&&item[4].preferred)?.[0]:null;
    return {model:initial||model,needsChoice:!personal.length&&models.length>0};
  }

  function localChoices({computer,selectors,forDraft,modelEndpoints,localAgentDetails,installedHarnesses,self,binding}){
    const options=[];
    const pairs=new Set();
    // A saved agent or a previously used harness can precede every other
    // selector. The menu follows the model inventory, independent of bindings.
    const positions=new Map([...modelEndpoints.keys()].map((id,i)=>[id,i]));
    function draftAgent(model){
      const id=model.split('[')[0];
      if(!computer.id)return localAgentDetails.get(id)||{};
      return {ag:computer.local_agents?.find(item=>item.id===id),
        ep:computer.local_models?.find(item=>item.agent_ids?.includes(id))};
    }
    function position(ag,ep){
      if(ag.network_endpoint){
        const key=ag.network_endpoint;
        const prefix='net:'+self+':';
        return positions.get(key.startsWith(prefix)?key.slice(prefix.length):key);
      }
      if(!computer.id)return positions.get(ag.endpoint_id);
      const peerRank=positions.get('net:'+computer.id+':'+ep?.id);
      const index=computer.local_models?.indexOf(ep);
      return peerRank??(index>=0?positions.size+index:undefined);
    }
    const pairKey=(endpoint,harness)=>JSON.stringify([endpoint,harness]);
    function add(selector,ag,ep){
      if(dustModel(ag,ep)){
        if(ag?.harness&&ag.harness!=='kotel')return;
        selector=selector.split('[')[0];
        if(options.some(choice=>choice.selector===selector))return;
      }
      options.push({selector,ag,ep,position:ag?position(ag,ep):undefined});
    }
    for(const selector of selectors){
      let {ag,ep}=draftAgent(selector);
      // The worker list can lag behind settings. Once the local inventory
      // is complete an orphaned selector must not become a launch option.
      // Older remote workers may publish selectors without endpoint details.
      if(forDraft&&!computer.id&&installedHarnesses.length&&(!ag||!ep))continue;
      if(ag?.disabled)continue;
      if(forDraft&&ag?.network_endpoint){
        const key=ag.network_endpoint;
        const here=self&&key.startsWith('net:'+self+':');
        ep=modelEndpoints.get(here?key.slice(self.length+5):key);
        if(!ep||!sharedModel(ep)||ep.online===false||ag.model&&ep.model&&ag.model!==ep.model)continue;
      }
      if(forDraft&&ag?.endpoint_id?.startsWith('net:')&&(!ep||!sharedModel(ep)||ep.online===false))continue;
      const teamBinding=(ag?.endpoint_id||ag?.network_endpoint)?.match(/^net:(ta-[a-f0-9]{32}):/);
      if(teamBinding&&!modelEndpoints.has(ag.endpoint_id||ag.network_endpoint))continue;
      if(!computer.id&&installedHarnesses.length&&ag?.harness&&!installedHarnesses.includes(ag.harness))continue;
      if(ag?.endpoint_id)pairs.add(pairKey(ag.endpoint_id,ag.harness||'kotel'));
      if(!forDraft||!ep?.engine_missing)add(selector,ag,ep);
    }
    if(!computer.id&&forDraft&&installedHarnesses.length){
      const savedPairs=new Map();
      for(const {ag} of localAgentDetails.values()){
        const key=pairKey(ag.endpoint_id,ag.harness||'kotel');
        if(!savedPairs.has(key))savedPairs.set(key,ag);
      }
      for(const [endpoint,ep] of modelEndpoints){
        if(!draftEndpointVisible(ep))continue;
        for(const harness of installedHarnesses){
          if(harness!=='kotel'&&dustModel(null,ep))continue;
          const pair=pairKey(endpoint,harness);
          if(pairs.has(pair))continue;
          // The settings response can arrive before the worker inventory.
          // Reuse the saved ID and never replace a disabled or restricted profile.
          const saved=savedPairs.get(pair);
          if(saved){
            if(!saved.disabled){
              const level=!dustModel(saved,ep)&&harness==='kotel'&&saved.reasoning_effort;
              add(saved.id+(level?'[effort='+level+']':''),saved,ep);
            }
            continue;
          }
          const ag=binding(pair,endpoint,harness,ep);
          add(ag.id,ag,ep);
          if(harness==='kotel'&&!dustModel(ag,ep)&&ep.reasoning_levels){
            for(const level of ep.reasoning_levels.split(','))add(ag.id+'[effort='+level+']',ag,ep);
          }
        }
      }
    }
    return options;
  }
  return {teamSource,sharedModel,effortRank,orderedModels,draftRuntime,draftEndpointVisible,draftModelSelection,localChoices,dustModel};
})();
