import { useState } from 'react'
import { Alert, Button, Form, Input, InputNumber, Modal, Select, Space, Table, Tag, message } from 'antd'
import { configVersions, environments, errorMessage, services as serviceApi } from '../api/client'
import { useConsole } from '../context/ConsoleContext'
import DangerConfirm from '../components/DangerConfirm'
import DiffView from '../components/DiffView'
import { useConsoleLoad } from '../hooks/useConsoleLoad'
import { ENVIRONMENTS } from '../utils/format'

export default function ConfigVersionsPage() {
  const [list, setList] = useState([])
  const [svcList, setSvcList] = useState([])
  const [loading, setLoading] = useState(false)
  const [yaml, setYaml] = useState('')
  const [open, setOpen] = useState(false)
  const [importOpen, setImportOpen] = useState(false)
  const [importPlan, setImportPlan] = useState(null)
  const [publishDiff, setPublishDiff] = useState(null)
  const [rollback, setRollback] = useState(null)
  const [syncDiff, setSyncDiff] = useState(null)
  const [syncBody, setSyncBody] = useState(null)
  const [busy, setBusy] = useState(false)
  const [form] = Form.useForm()
  const [syncForm] = Form.useForm()
  const { environment, canWrite } = useConsole()

  const load = (isCancelled = () => false) => {
    setLoading(true)
    Promise.all([
      configVersions.list(environment),
      serviceApi.list(environment).catch(() => []),
    ])
      .then(([rows, services]) => {
        if (isCancelled()) return
        setList(rows || [])
        setSvcList(services || [])
      })
      .catch((err) => {
        if (!isCancelled()) message.error(errorMessage(err, '加载失败'))
      })
      .finally(() => {
        if (!isCancelled()) setLoading(false)
      })
  }
  useConsoleLoad(load)

  const onPreviewPublish = async () => {
    try {
      const diff = await configVersions.previewPublish({ environment })
      setPublishDiff(diff)
    } catch (err) {
      message.error(errorMessage(err, '预览失败'))
    }
  }

  const onPublish = async () => {
    setBusy(true)
    try {
      await configVersions.publish({ environment, summary: 'console snapshot' })
      message.success('已保存版本快照')
      setPublishDiff(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '保存快照失败'))
    } finally {
      setBusy(false)
    }
  }

  const onPreviewRollback = async (row) => {
    try {
      const diff = await configVersions.previewRollback(row.id)
      setRollback({ row, diff })
    } catch (err) {
      message.error(errorMessage(err, '预览失败'))
    }
  }

  const onRollback = async () => {
    setBusy(true)
    try {
      await configVersions.rollback(rollback.row.id)
      message.success('已回滚')
      setRollback(null)
      load()
    } catch (err) {
      message.error(errorMessage(err, '回滚失败'))
    } finally {
      setBusy(false)
    }
  }

  const onExport = async () => {
    try {
      const res = await configVersions.exportYaml(environment)
      setYaml(res.yaml || '')
      setOpen(true)
    } catch (err) {
      message.error(errorMessage(err, '导出失败'))
    }
  }

  const onImport = async (values) => {
    try {
      const plan = await configVersions.importYaml({ environment, yaml: values.yaml }, true)
      setImportPlan({ yaml: values.yaml, plan })
    } catch (err) {
      message.error(errorMessage(err, '预检失败'))
    }
  }

  const onApplyImport = async () => {
    setBusy(true)
    try {
      await configVersions.importYaml({ environment, yaml: importPlan.yaml })
      message.success('已导入')
      setImportPlan(null)
      setImportOpen(false)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '导入失败'))
    } finally {
      setBusy(false)
    }
  }

  const onPreviewSync = async (values) => {
    const body = {
      from: values.from,
      to: values.to,
      upstream_overrides: (values.overrides || []).filter((item) => item?.service),
    }
    try {
      const diff = await environments.preview(body)
      setSyncBody(body)
      setSyncDiff(diff)
    } catch (err) {
      message.error(errorMessage(err, '预览失败'))
    }
  }

  const onSync = async () => {
    setBusy(true)
    try {
      await environments.sync(syncBody)
      message.success('环境已同步')
      setSyncDiff(null)
    } catch (err) {
      message.error(errorMessage(err, '同步失败'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      <Alert
        style={{ marginBottom: 16 }}
        type="info"
        showIcon
        message="版本快照 ≠ 实时保存"
        description="服务、路由和插件在资源页保存时就已经立即写入 Kong。这里的「保存版本快照」只记录当前已生效状态，方便以后 Diff 对比和回滚，不会再次向 Kong 发布一套新配置。"
      />
      <Space style={{ marginBottom: 16 }} wrap>
        <Tag color={environment === 'prod' ? 'red' : 'blue'}>{environment}</Tag>
        {canWrite && <Button type="primary" onClick={onPreviewPublish}>保存版本快照</Button>}
        <Button onClick={onExport}>导出 decK YAML</Button>
        {canWrite && <Button onClick={() => setImportOpen(true)}>导入 decK YAML</Button>}
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        columns={[
          { title: '版本', dataIndex: 'version_number', width: 80 },
          { title: '环境', dataIndex: 'environment', width: 100 },
          { title: '状态', dataIndex: 'status', width: 160, render: (value) => <Tag color={value === 'published' ? 'green' : 'default'}>{value === 'published' ? '快照已保存' : value}</Tag> },
          { title: '说明', dataIndex: 'change_summary' },
          { title: '时间', dataIndex: 'created_at' },
          { title: '操作', width: 120, render: (_, row) => canWrite ? (
            <Button type="link" size="small" onClick={() => onPreviewRollback(row)}>回滚</Button>
          ) : null },
        ]}
      />
      {canWrite && (
        <Form
          form={syncForm}
          layout="vertical"
          style={{ marginTop: 24 }}
          onFinish={onPreviewSync}
          initialValues={{ from: environment === 'prod' ? 'staging' : environment, to: environment === 'prod' ? 'prod' : 'staging' }}
        >
          <Space align="start" wrap>
            <Form.Item name="from" label="从"><Select options={ENVIRONMENTS} style={{ width: 140 }} /></Form.Item>
            <Form.Item name="to" label="到"><Select options={ENVIRONMENTS} style={{ width: 140 }} /></Form.Item>
          </Space>
          <Form.List name="overrides">
            {(fields, { add, remove }) => (
              <div>
                {fields.map((field) => (
                  <Space key={field.key} align="baseline">
                    <Form.Item name={[field.name, 'service']} label="服务">
                      <Select style={{ width: 180 }} options={svcList.map((item) => ({ value: item.name, label: item.name }))} />
                    </Form.Item>
                    <Form.Item name={[field.name, 'host']} label="目标 Host"><Input placeholder="prod.internal" /></Form.Item>
                    <Form.Item name={[field.name, 'port']} label="目标端口"><InputNumber min={1} max={65535} /></Form.Item>
                    <Button type="link" onClick={() => remove(field.name)}>移除</Button>
                  </Space>
                ))}
                <Button onClick={() => add({ service: svcList[0]?.name })} style={{ marginRight: 8 }}>添加上游覆盖</Button>
              </div>
            )}
          </Form.List>
          <Button htmlType="submit" style={{ marginTop: 12 }}>预览环境同步</Button>
        </Form>
      )}
      <Modal title="decK YAML" open={open} onCancel={() => setOpen(false)} onOk={() => setOpen(false)} width={720}>
        <Input.TextArea rows={16} value={yaml} readOnly />
      </Modal>
      <Modal title="导入 decK YAML" open={importOpen} onCancel={() => setImportOpen(false)} onOk={() => form.submit()} okText="预检" destroyOnClose>
        <Form form={form} layout="vertical" onFinish={onImport}>
          <Form.Item name="yaml" label="YAML" rules={[{ required: true }]}><Input.TextArea rows={12} /></Form.Item>
        </Form>
      </Modal>
      <Modal
        title="decK 导入预检"
        open={Boolean(importPlan)}
        onCancel={() => setImportPlan(null)}
        onOk={onApplyImport}
        confirmLoading={busy}
        okText="应用导入"
        okButtonProps={{ disabled: importPlan ? !importPlan.plan?.valid : true }}
        width={720}
      >
        <Alert
          type={importPlan?.plan?.valid ? 'success' : 'error'}
          showIcon
          style={{ marginBottom: 12 }}
          message={importPlan?.plan?.valid ? '预检通过，尚未写入数据库或 Kong' : '存在冲突，不能导入'}
        />
        <Table size="small" pagination={false} rowKey={(row, index) => `c-${index}`} dataSource={importPlan?.plan?.creates || []} columns={[{ title: '创建', dataIndex: 'kind' }, { title: '名称', dataIndex: 'name' }]} />
        <Table size="small" pagination={false} rowKey={(row, index) => `u-${index}`} dataSource={importPlan?.plan?.updates || []} columns={[{ title: '更新', dataIndex: 'kind' }, { title: '名称', dataIndex: 'name' }]} />
        <Table size="small" pagination={false} rowKey={(row, index) => `x-${index}`} dataSource={importPlan?.plan?.conflicts || []} columns={[{ title: '冲突', dataIndex: 'kind' }, { title: '名称', dataIndex: 'name' }, { title: '原因', dataIndex: 'reason' }]} />
      </Modal>
      <Modal title={`保存 ${environment} 版本快照`} open={Boolean(publishDiff)} onCancel={() => setPublishDiff(null)} onOk={onPublish} confirmLoading={busy} width={860} okText="确认保存">
        <DiffView diff={publishDiff} />
      </Modal>
      <DangerConfirm
        open={Boolean(rollback)}
        title="回滚版本"
        environment={rollback?.row?.environment}
        confirmName={rollback ? `v${rollback.row.version_number}` : ''}
        confirmLoading={busy}
        okText="确认回滚"
        description="回滚会把该环境的服务、路由和插件恢复到所选快照，并立即同步到 Kong。"
        onCancel={() => setRollback(null)}
        onConfirm={onRollback}
      >
        <DiffView diff={rollback?.diff} />
      </DangerConfirm>
      <Modal title="环境同步预览" open={Boolean(syncDiff)} onCancel={() => setSyncDiff(null)} onOk={onSync} confirmLoading={busy} width={860} okText="执行同步">
        <DiffView diff={syncDiff} />
      </Modal>
    </div>
  )
}
