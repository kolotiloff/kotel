// Older reports carry a mix of runner diagnostics and localized summaries.
// Only describe recognized failures. Paths, server replies and unknown tool
// names belong in the original local trial, never in the chart or a tooltip.
window.benchmarkMessages = (() => {
  'use strict';

  const tools = new Map([
    ['edit_file', 'Не удалось изменить файл'],
    ['write_file', 'Не удалось записать файл'],
    ['read_file', 'Не удалось прочитать файл'],
    ['list_files', 'Не удалось получить список файлов'],
    ['grep', 'Не удалось выполнить поиск по файлам'],
    ['run_command', 'Не удалось выполнить команду'],
    ['read_task', 'Не удалось прочитать задание'],
    ['report', 'Не удалось отправить отчёт'],
    ['ask', 'Не удалось отправить вопрос'],
    ['ask_owner', 'Не удалось отправить вопрос'],
  ]);

  function repeatedTool(name, n) {
    const action = tr(tools.get(name) || 'Не удалось выполнить действие');
    if (n === 1) return action;
    const suffix = n % 10 === 1 && n % 100 !== 11 ? 'после {n} попытки' : 'после {n} попыток';
    return action + ' ' + tr(suffix).replace('{n}', n);
  }

  const missingProgram = /executable file not found in \$PATH|CLI не найден в PATH|^Нет CLI$|не найден исполняемый файл агента/i;
  function timeoutLabel(seconds, limit) {
    const label = seconds % 60 === 0 ? tr('{n} мин').replace('{n}', seconds / 60) : tr('{n} с').replace('{n}', seconds);
    return (limit ? tr('Превышен лимит на задание ({time})') : tr('Время ожидания истекло через {time}')).replace('{time}', label);
  }

  function cause(message, participant) {
    const text = String(message || '').trim();
    if (participant?.computer && text.endsWith('Нет доступа через «Мою сеть»')) {
      const hint = tr('Включите доступ «Моя сеть» на {computer}').replace('{computer}', () => participant.computer);
      if (text.startsWith('Модель загружена.')) return tr('Модель загружена.') + ' ' + hint;
      if (text.startsWith('Модель выгружена.')) return tr('Модель выгружена.') + ' ' + hint;
      return hint;
    }
    if (missingProgram.test(text)) {
      const id = participant?.provider;
      const name = id && id !== 'local' && window.__kotelLocalAPI.providerName(id);
      return name && name !== id
        ? tr('Котёл не нашёл {agent} на этом компьютере').replace('{agent}', name)
        : tr('Котёл не нашёл программу агента на этом компьютере');
    }
    const idle = /^Нет данных от модели в течение ([1-9]\d{0,6}) с$/.exec(text);
    if (idle) return tr('Нет данных от модели в течение {n} с').replace('{n}', idle[1]);
    const timeout = /^(benchmark trial time limit|context deadline exceeded) \(([1-9]\d{0,6}) s\)$/.exec(text);
    if (timeout) return timeoutLabel(Number(timeout[2]), timeout[1] === 'benchmark trial time limit');
    const repeat = /^stopped after ([1-9]\d{0,8}) identical tool errors \((.+)\)$/.exec(text);
    if (repeat) return repeatedTool(repeat[2], Number(repeat[1]));
    const steps = /^(?:достигнут лимит шагов|reached step limit) \((\d+)(?: steps)?\)/i.exec(text);
    if (steps) return tr('Агент исчерпал лимит шагов ({n})').replace('{n}', steps[1]);

    for (const [pattern, label] of reasons) {
      if (pattern.test(text)) return tr(label);
    }
    return '';
  }

  const reasons = [
    [/^Не удалось получить оценку модели-судьи$/, 'Не удалось получить оценку модели-судьи'],
    [/^Модель-судья не дала однозначного ответа$/, 'Модель-судья не дала однозначного ответа'],
    [/соединение с удалённой моделью прервано|удалённая модель недоступна.*(?:\bEOF\b|connection reset|broken pipe)/i, 'Соединение с удалённой моделью прервано'],
    [/сеть Котла изменилась/i, 'Сеть Котла изменилась'],
    [/не удалось подтвердить подлинность сервера/i, 'Не удалось подтвердить подлинность сервера'],
    [/\/models(?:["' ]|$).*(?:deadline exceeded|timed? ?out)/i, 'Сервер не успел передать список моделей'],
    [/повторяются одинаковые|повтора одинаковых вызовов/i, 'Агент повторял одинаковые или недопустимые действия'],
    [/не вернула (?:итоговый )?ответ|вернула пустой ответ/i, 'Модель не дала итогового ответа'],
    [/не вернула ожидаемый вызов/i, 'Модель не указала, какое действие выполнить'],
    [/лимита токенов/i, 'Ответ оборвался из-за лимита токенов'],
    [/exceeds?.*(?:context length|context window|context size)|maximum context length|context (?:size|length) (?:has been )?exceeded|контекстное окно переполнено/i, 'Запрос не поместился в контекстное окно модели'],
    [/поток ответа модели оборвался|unexpected EOF/i, 'Ответ оборвался до завершения'],
    [/повреждено событие|не удалось прочитать поток событий|модель продолжила ответ/i, 'Не удалось прочитать ответ агента'],
    [/слишком большой ответ модели/i, 'Ответ модели слишком большой'],
    [/не подтвердила? завершение/i, 'Агент не подтвердил завершение задания'],
    [/агент отключён или не найден/i, 'Агент отключён или Котёл не нашёл его программу'],
    [/идёт обновление агента/i, 'Агент обновляется'],
    [/этот агент не поддерживает бенчмарки/i, 'Этот агент не поддерживает бенчмарки'],
    [/неизвестное или повторное задание/, 'Проверьте список заданий для бенчмарка'],
    [/invalid model selection|needs its CLI model ID/i, 'Проверьте выбор модели и уровня рассуждения'],
    [/локальная модель не найдена/i, 'Локальная модель не найдена'],
    [/Модель загружена\. Нет доступа через «Мою сеть»/i, 'Модель загружена. Нет доступа через «Мою сеть»'],
    [/Модель выгружена\. Нет доступа через «Мою сеть»/i, 'Модель выгружена. Нет доступа через «Мою сеть»'],
    [/Нет доступа через «Мою сеть»/i, 'Нет доступа через «Мою сеть»'],
    [/Компьютер не передал имя модели/i, 'Компьютер не передал имя модели'],
    [/Загрузите модель на выбранном компьютере/i, 'Загрузите модель на выбранном компьютере'],
    [/модель не подтвердила загрузку/i, 'Не удалось подтвердить загрузку модели'],
    [/модель выгружена|модель не загружена/i, 'Загрузите модель в настройках'],
    [/некорректный адрес модели|empty endpoint base_url/i, 'Проверьте адрес сервера модели'],
    [/компьютер не в сети/i, 'Компьютер не в сети'],
    [/модель недоступна по сети/i, 'Модель недоступна по сети'],
    [/context deadline exceeded|timed? ?out|deadline has elapsed/i, 'Время ожидания истекло'],
    [/^(?:context canceled|cancelled|canceled)$|returned 502:.*context canceled/i, 'Выполнение отменено'],
    [/connection refused|no such host|network is unreachable|connection reset/i, 'Не удалось связаться с сервером модели'],
    [/returned 401\b/i, 'Сервер модели не принял данные для входа'],
    [/returned 403\b/i, 'Сервер не разрешил доступ к модели'],
    [/returned 429\b/i, 'Сервер ограничил число запросов'],
    [/returned 5\d\d\b/i, 'Сервер модели завершил запрос с ошибкой'],
    [/permission denied|access is denied/i, 'Недостаточно прав для выполнения задания'],
    [/no space left on device/i, 'На диске не хватило места'],
    [/не завершил задание|exit status \d+|signal: /i, 'Агент остановился, не завершив задание'],
    [/Проверка не поддерживает эту конструкцию/, 'Котёл не смог проверить эту часть решения'],
  ];

  const actions = new Map([
    ['Котёл завершает работу', 'Котёл завершает работу'],
    ['выберите хотя бы одну доступную модель или агента', 'Выберите хотя бы одну доступную модель или агента'],
    ['модель не указана или выбрана дважды', 'Выберите модель и уберите повторяющиеся варианты'],
    ['a benchmark run is already in progress', 'Бенчмарк уже запущен'],
    ['select at least one model/agent', 'Выберите хотя бы одну модель или агента'],
    ['select at least one benchmark', 'Выберите хотя бы одно задание'],
    ['запуск агентов отключён', 'Запуск агентов отключён'],
    ['запуск агентов приостановлен', 'Запуск агентов приостановлен'],
    ['состав участников изменился, проверьте выбор моделей', 'Список моделей изменился. Проверьте выбор моделей.'],
  ]);

  function actionError(error, fallback) {
    // Preserve recovery commands and uncertain submission outcomes.
    if (error.state || error.command || error.hint) return error;
    const label = actions.get(error.message);
    return Error(label ? tr(label) : cause(error.message) || tr(fallback));
  }

  return {cause, actionError, timeoutLabel};
})();
