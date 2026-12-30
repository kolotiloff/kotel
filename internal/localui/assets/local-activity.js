'use strict';

// Convert local worker progress into the same activity rows as cloud tools.
// Keep all matching state scoped to a single command in the current feed.
window.createLocalActivity=function({toolAction,actionTitle,actionCount,commandText,commandCaption}){
  function record(result,event){
    if(event.description.startsWith('local:harness:')){
      (result.harnessSteps??=[]).push(event);
    }else result.localDetail=event.description;
  }

  // Normalize runner events to the same actions as individual provider tools.
  // Keep measurements in the tooltip and the Steps panel, out of the command.
  function harness(agent,raw,result,active,failed){
    const steps=result.harnessSteps;
    if(!steps&&!(agent==='local'&&/^(OpenCode|Qwen Code|Pi|Codex CLI) \d/.test(raw)))return null;
    const names={read:'read',edit:'edit',write:'write',grep:'grep',glob:'glob',list:'list',bash:'bash',
      skill:'skill',lookup:'tool_search',stdin:'',tool:''};
    const rows=[],requests=new Map(),pendingRows=[];
    const codex=/^Codex CLI(?: |$)/.test(raw);
    const millis=ms=>(ms==='0'?'<1':(+ms).toLocaleString(amLocale))+tr(' мс');
    let current;
    for(const {description,at,text} of steps||[]){
      const hit=/^local:harness:(\d+):([a-z]+)(?:_(pending|error))?(?::(\d*)(?::(.*))?)?$/.exec(description);
      if(!hit)continue;
      const [,id,name,state,ms,target]=hit;
      if(name==='workspace'){
        const tool=requests.get(id)?.failedShell;
        if(tool&&target==='notConfigured')tool.diagnostic=tr('Изолированная среда Codex CLI в Windows не настроена');
        if(tool&&target==='updateRequired')tool.diagnostic=tr('Изолированная среда Codex CLI в Windows требует обновления');
        continue;
      }
      if(!Object.hasOwn(names,name)&&name!=='start'&&name!=='reply'&&name!=='script')continue;
      let request=requests.get(id);
      if(!request){
        request={step:+id,label:tr('Шаг {n}').replace('{n}',id),tools:[],groups:new Map(),early:new Set(),at};
        requests.set(id,request);
      }
      // A CLI can confirm a tool after a newer model request has started.
      if(!current||request.step>current.step)current=request;
      if(name==='start'&&ms&&request.step===1)request.launch=tr('До первого запроса')+' '+millis(ms);
      if(ms&&(name==='reply'||name==='stdin'||name==='script'||state==='pending'))request.duration=tr('Запрос к модели')+' '+(+ms/1000).toLocaleString(amLocale,{maximumFractionDigits:2})+tr(' с');
      if(name==='script'){request.script=true;request.at=at;continue;}
      if(name==='stdin'){
        request.tools.push({name,done:true,at});
        continue;
      }
      if(name==='start')continue;
      if(name==='reply'){request.reply=true;request.at=at;continue;}
      // Assign the ordinal in request order, independently for each tool type.
      // Older workers omit slot numbers on sequential results.
      const pending=state==='pending';
      const slot=!pending&&/^slot=(\d+)(:declined)?$/.exec(target||'');
      let group=request.groups.get(name);
      if(!group){
        group={requested:0,next:0,slots:new Map()};
        request.groups.set(name,group);
      }
      const index=pending?group.requested++:slot?Number(slot[1]):group.next;
      const tool=group.slots.get(index)||{name};
      group.slots.set(index,tool);
      if(pending){
        request.early.delete(tool);
        request.tools.push(tool);
        const command=name==='bash'&&text?.startsWith('run_command ')?text.slice('run_command '.length):'';
        Object.assign(tool,{requested:true,target,command,hidden:text==='command_hidden',at});
      }
      else {
        if(tool.done)continue;
        if(!tool.requested)request.early.add(tool);
        Object.assign(tool,{done:true,failed:state==='error',declined:state==='error'&&name==='bash'&&!!slot?.[2],ms});
        if(name==='bash'&&!tool.declined)tool.exitCode=/^command_exit:(\d{1,10})$/.exec(text||'')?.[1];
        if(name==='bash'&&tool.failed&&!tool.declined)request.failedShell=tool;
        while(group.slots.get(group.next)?.done)group.next++;
        request.at=at;
      }
    }
    for(const request of requests.values()){
      // Truncated history may have confirmations without the original inputs.
      for(const tool of request.early)request.tools.push(tool);
      // Older Codex feeds used a generic pending item for the outer call
      // and separate command results. Keep only the actual actions if known.
      if(codex&&request.tools.some(tool=>tool.name==='tool'&&!tool.done&&!tool.target)){
        request.wrapper=true;
        request.tools=request.tools.filter(tool=>tool.name!=='tool'||tool.done||tool.target);
      }
      if((request.script||request.wrapper)&&!request.tools.length&&(!active||request!==current)){
        rows.push({kind:'integration',label:request.label+' · '+tr('Запрошен вызов инструмента'),
          body:'',source:[request.label,request.launch,request.duration].filter(Boolean).join('\n')});
      }
      for(const tool of request.tools){
        const target=tool.command||tool.target||'';
        const action=toolAction({title:names[tool.name],text:tool.name==='grep'?'':target});
        if(tool.name==='grep'&&target)action.label=actionTitle(tr('Поиск по содержимому'),target);
        if(tool.name==='tool')action.kind='integration';
        if(tool.name==='stdin'){
          action.kind='integration';
          action.label=tr('Запрос к запущенной команде');
        }
        const reason=tool.declined?tr('Команда отклонена'):tool.failed?tr('Ошибка'):'';
        const duration=tool.ms?tr('Выполнение инструмента')+' '+millis(tool.ms):'';
        const first=tool===request.tools[0];
        const source=[request.label,first&&request.launch,first&&request.duration,duration].filter(Boolean).join('\n');
        const nested=codex&&(request.script||request.wrapper)&&!tool.requested;
        if(nested){
          const label=tool.name==='bash'?(tool.failed?tr('Команда'):tr('Команда выполнена')):
            tool.name==='edit'?(tool.failed?tr('Изменение файла'):tr('Файлы изменены')):tr('Вызов инструмента');
          action.label=request.label+' · '+label;
        }
        const summaryOnly=tool.name==='bash'&&!tool.command&&!nested;
        // A normalized verb is a caption, not an expandable shell command.
        // Keep real diagnostics, redactions and full owner previews distinct.
        const summary=summaryOnly&&!tool.hidden;
        if(summary&&!target&&tool.done)action.label=tool.failed?tr('Команда'):tr('Команда выполнена');
        const hint=summary&&(target?tr('В истории есть только название команды'):tr('В истории есть только статус команды'));
        const exit=tool.exitCode&&tr('Код выхода — {n}').replace('{n}',tool.exitCode);
        const body=[(!summary||tool.diagnostic)&&target,tool.diagnostic,summaryOnly&&tool.hidden&&tr('Команда скрыта для защиты данных'),exit].filter(Boolean).join('\n');
        const row={...action,body,reason,source:[source,hint].filter(Boolean).join('\n'),shell:!!tool.command};
        if(!tool.done){
          // A request is not evidence that a file was changed.
          row.kind='integration';
          if(active&&request===current){
            row.runner=true;
            row.at=tool.at;
            row.label=tr('Ожидание инструмента')+' — '+action.label;
            pendingRows.push(row);
            continue;
          }
          row.label=tr('Результат не подтверждён')+' — '+action.label;
        }
        rows.push(row);
      }
    }
    // Text-only answers have no tool row. Keep the worker's measured
    // startup and latest request separate from first-token latency.
    const recent=requests.size&&!requests.has('1')?tr('Показаны последние шаги'):'';
    const timing=[requests.size&&raw,recent,requests.get('1')?.launch,current?.duration&&current.step>1?current.label:'',current?.duration].filter(Boolean).join(', ');
    if(pendingRows.length)rows.push(...pendingRows);
    else if(active||(failed&&!current?.tools.some(tool=>!tool.done))){
      let label=current?.reply?tr('Завершение ответа'):current?.script?tr('Выполнение кода'):current?.wrapper?tr('Вызов инструмента'):current?.tools.length?tr('Ожидание следующего шага'):
        current?tr('Запрос к модели'):tr('Запуск агента');
      if(codex&&current&&active)label=current.label+' · '+label;
      // A bare step number belongs on the live heading. Keep the last
      // step visible on failure, when the live heading is gone.
      const measurements=current&&!current.tools.length?[current.launch,current.duration].filter(Boolean):[];
      const detail=[current?.label,...measurements].filter(Boolean).join('\n');
      // A final model reply does not confirm that the CLI finished cleanly.
      const unverified=failed&&current?.reply;
      rows.push({kind:'integration',runner:true,label,at:current?.at,source:unverified?detail:current?.label,
        failure:failed&&(unverified?tr('Ответ не подтверждён'):tr('Ошибка агента')),
        body:unverified||(active&&!measurements.length)?'':detail,shell:false});
    }
    return {rows,timing};
  }
  // Both current and historical built-in calls use the normal tool group.
  // Counts come only from the worker, never from parsing file contents.
  function builtin(raw,detail,active,failed){
    const match=/^(list_files|read_file|grep|write_file|edit_file|run_command) ([\s\S]+)$/.exec(raw);
    if(!match)return;
    const [,name,arg]=match;
    const [,kind,a,b,c,d]=/^local:(\w+)(?::(-?\d+))?(?::(\d+))?(?::(\d+|true|false))?(?::(true|false))?$/.exec(detail||'')||[];
    const files=n=>actionCount(+n,[tr('файл'),tr('файла'),tr('файлов')]);
    const hits=n=>actionCount(+n,[tr('совпадение'),tr('совпадения'),tr('совпадений')]);
    const extra=tr('достигнут лимит');
    const root=tr('Папка проекта');
    let body=arg,stats='',reason='',activity='';
    if(name==='list_files'){
      if(arg==='.')body=root;
      activity='list:'+arg;
      if(kind==='list')stats=[files(a),actionCount(+b,[tr('папка'),tr('папки'),tr('папок')]),c==='true'&&extra].filter(Boolean).join(', ');
    }else if(name==='read_file'){
      activity='read:'+arg;
      if(kind==='read')stats=+c===0?tr('Пустой файл'):+a===1&&+b===+c
        ?actionCount(+c,[tr('строка'),tr('строки'),tr('строк')])
        :tr('строки {range} из {total}').replace('{range}',a+'–'+b).replace('{total}',c);
    }else if(name==='grep'){
      const project=arg.endsWith(' .'),query=project?arg.slice(0,-2):arg;
      activity='search:'+query;
      body=[query,project&&root].filter(Boolean).join('\n');
      if(kind==='scan')stats=tr('Проверено файлов — {n}').replace('{n}',a)+', '+hits(b);
      if(kind==='grep'){
        stats=+a?tr('{hits} в {files}').replace('{hits}',hits(a)).replace('{files}',actionCount(+b,[tr('файле'),tr('файлах'),tr('файлах')])):tr('Совпадений нет');
        body+='\n'+tr('Проверено файлов — {n}').replace('{n}',c);
      }
    }else if(name==='run_command'){
      if(kind==='running'&&active)stats=tr('Команда выполняется {n} с').replace('{n}',a);
      if(kind==='exec'&&+a>=0)stats=tr('Код выхода — {n}').replace('{n}',a);
      if(kind==='command_timeout')reason=tr('Истекло время выполнения команды ({n} с)').replace('{n}',a);
    }else{
      if(kind==='edit')stats=window.formatMegabyteNumber(a)+' → '+window.formatMegabytes(b);
      if(kind==='write')stats=window.formatMegabytes(a);
    }
    if(kind==='timeout')reason=tr('Истекло время поиска');
    if(kind==='interrupted')stats=tr('Остановлено для уточнения');
    if(kind==='stopped')reason=tr('Команда остановлена');
    const shell=name==='run_command';
    const action=toolAction({title:shell||activity?'Bash':'Edit',text:arg},activity);
    const caption=failed||reason||(!shell&&!activity)?action.label:commandCaption(shell?commandText(arg):arg,activity,active);
    return {...action,caption,body:[body,stats,reason].filter(Boolean).join('\n'),reason,shell};
  }
  return {record,harness,builtin};
};
