import { Icon } from './Icon'
import { ValidationBadge } from './OverviewPage'
import { beijingTime } from './time'
import type { OutcomeFinding, OutcomeTask } from './outcomes'
import {
  downloadOutcomeFindingMarkdown, outcomeAttempts, outcomeDynamicLabels, outcomeEvidence, outcomeFindingProse,
  outcomeModuleLabel, outcomeSeverityLabels, outcomeVerdictLabels,
} from './outcomes'

export default function OutcomeFindingReport({ item, row, onBack, onOpenTask }: {
  item: OutcomeTask
  row: OutcomeFinding
  onBack: () => void
  onOpenTask: (projectId: string, taskId: string) => void
}) {
  const { task } = item
  const f = row.finding
  const attempts = outcomeAttempts(task, f)
  const evidence = outcomeEvidence(task, f)
  const validation = f.dynamic_validation
  const prose = outcomeFindingProse(task, f)
  return <div className="outcome-report">
    <header className="outcome-report-head">
      <button type="button" className="button outcome-report-back" onClick={onBack}><Icon name="chevron" size={14}/> 返回成果总结</button>
      <div className="outcome-report-heading">
        <div className="outcome-report-kicker">{item.projectName}<span>·</span>{outcomeModuleLabel(task.module)}<span>·</span>{task.name}</div>
        <div className="outcome-report-title">
          <span className={`severity severity-${f.severity}`}>{outcomeSeverityLabels[f.severity] || f.severity}</span>
          <h1>{f.title || '未命名漏洞'}</h1>
          <ValidationBadge status={row.dynamic}/>
        </div>
        <div className="outcome-report-sub"><code>{f.id}</code><span>·</span><span>{f.category || outcomeModuleLabel(f.module)}</span><span>·</span><span>判定：{outcomeVerdictLabels[f.verdict] || f.verdict || '未记录'}</span></div>
      </div>
      <div className="outcome-report-actions">
        <button type="button" className="button outcome-report-export" onClick={() => downloadOutcomeFindingMarkdown(item, row)}><Icon name="download" size={15}/> 导出该发现报告</button>
        <button type="button" className="button outcome-report-task" onClick={() => onOpenTask(task.project_id, task.id)}><Icon name="arrow" size={15}/> 查看任务</button>
      </div>
    </header>
    <div className="outcome-report-grid">
      <div className="outcome-report-main">
        <section className="outcome-report-card">
          <h2>摘要</h2>
          <p className="outcome-report-prose">{prose}</p>
        </section>
        <section className="outcome-report-card">
          <h2>漏洞报告</h2>
          <div className="outcome-report-sections">
            <section>
              <h3>概述</h3>
              <p>{prose}</p>
            </section>
            <section>
              <h3>利用条件</h3>
              <p>{f.acceptance?.trim() || '未记录'}</p>
            </section>
            <section>
              <h3>危害描述</h3>
              <p>{f.analysis?.impact?.trim() || '未记录'}</p>
            </section>
            <section>
              <h3>复现流程和 PoC</h3>
              {validation?.detail && <p className="outcome-validation-line"><strong>{outcomeDynamicLabels[row.dynamic]}</strong>：{validation.detail}</p>}
              {attempts.map(attempt => <div className="outcome-attempt" key={attempt.id}>
                <strong>{attempt.id} · {attempt.status || '未记录'}</strong>
                <p>{attempt.detail || '未记录详情'}</p>
                {!!attempt.evidence_ids?.length && <small>证据：{attempt.evidence_ids.join('、')}</small>}
              </div>)}
              {!validation?.detail && !attempts.length && <p>未记录验证过程。</p>}
            </section>
            <section>
              <h3>关联证据记录</h3>
              <p className="outcome-evidence-intro">以下内容由该发现关联的证据链接合并生成，随本报告一并保存与导出。</p>
              {evidence.map(record => <div className="outcome-evidence" key={record.id}>
                <div><strong>{record.title || record.kind || '证据'}</strong><code>{record.id}</code><span className="type-tag">{record.kind || '证据'}</span></div>
                <pre>{record.content?.trim() || '（无文本内容）'}</pre>
              </div>)}
              {!evidence.length && <p>未关联证据记录。</p>}
            </section>
            <section>
              <h3>攻击原理</h3>
              <p>{f.analysis?.cause?.trim() || '未记录'}</p>
            </section>
            {f.analysis?.remediation?.trim() && <section>
              <h3>修复建议</h3>
              <p>{f.analysis.remediation}</p>
            </section>}
          </div>
        </section>
        {!!f.gates?.length && <section className="outcome-report-card">
          <h2>证据闸</h2>
          <ul className="outcome-gates">{f.gates.map(gate => <li key={gate.id}><span className="type-tag">{gate.status || '未记录'}</span><strong>{gate.title || gate.id}</strong><p>{gate.detail}</p></li>)}</ul>
        </section>}
      </div>
      <aside className="outcome-report-side" aria-label="漏洞状态">
        <section className="outcome-report-card outcome-status-card">
          <h2>状态</h2>
          <dl className="outcome-status-list">
            <div><dt>漏洞 ID</dt><dd><code>{f.id}</code></dd></div>
            <div><dt>严重等级</dt><dd><span className={`severity severity-${f.severity}`}>{outcomeSeverityLabels[f.severity] || f.severity}</span></dd></div>
            <div><dt>验证状态</dt><dd><ValidationBadge status={row.dynamic}/></dd></div>
            <div><dt>判定</dt><dd>{outcomeVerdictLabels[f.verdict] || f.verdict || '未记录'}</dd></div>
            <div><dt>漏洞类型</dt><dd>{f.category || '—'}</dd></div>
            <div><dt>所属模块</dt><dd>{outcomeModuleLabel(f.module)}</dd></div>
            <div><dt>所属任务</dt><dd><button type="button" className="inline-link" onClick={() => onOpenTask(task.project_id, task.id)}>{task.name}</button></dd></div>
            <div><dt>所属项目</dt><dd>{item.projectName}</dd></div>
            <div><dt>合并证据</dt><dd>{evidence.length} 条</dd></div>
            <div><dt>验证记录</dt><dd>{attempts.length} 条</dd></div>
            <div><dt>更新时间</dt><dd>{beijingTime(item.updatedAt, 'full')}</dd></div>
          </dl>
        </section>
      </aside>
    </div>
  </div>
}
