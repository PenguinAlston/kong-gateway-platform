import { useEffect, useState } from 'react'
import { Button, Form, Input, Modal, Popconfirm, Select, Space, Table, Tag, message } from 'antd'
import { configVersions, environments, errorMessage } from '../api/client'
import { useConsole } from '../context/ConsoleContext'

const envOptions = [
  { value: 'dev', label: 'dev' },
  { value: 'staging', label: 'staging' },
  { value: 'prod', label: 'prod' },
]

export default function ConfigVersionsPage() {
  const [list, setList] = useState([])
  const [loading, setLoading] = useState(false)
  const { environment, epoch, canWrite } = useConsole()
  const [yaml, setYaml] = useState('')
  const [open, setOpen] = useState(false)
  const [importOpen, setImportOpen] = useState(false)
  const [form] = Form.useForm()

  const load = () => {
    setLoading(true)
    configVersions.list(environment)
      .then((rows) => setList(rows || []))
      .catch((err) => message.error(errorMessage(err, '加载失败')))
      .finally(() => setLoading(false))
  }
  useEffect(load, [environment, epoch])

  const onPublish = async () => {
    try {
      await configVersions.publish({ environment, summary: 'console publish' })
      message.success('已发布')
      load()
    } catch (err) {
      message.error(errorMessage(err, '发布失败'))
    }
  }

  const onRollback = async (id) => {
    try {
      await configVersions.rollback(id)
      message.success('已回滚')
      load()
    } catch (err) {
      message.error(errorMessage(err, '回滚失败'))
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
      await configVersions.importYaml({ environment, yaml: values.yaml })
      message.success('已导入')
      setImportOpen(false)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '导入失败'))
    }
  }

  const onSync = async (values) => {
    try {
      await environments.sync(values)
      message.success('环境已同步')
    } catch (err) {
      message.error(errorMessage(err, '同步失败'))
    }
  }

  return (
    <div>
      <Space style={{ marginBottom: 16 }} wrap>
        {canWrite && <Button type="primary" onClick={onPublish}>发布当前配置</Button>}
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
          { title: '状态', dataIndex: 'status', width: 120, render: (v) => <Tag>{v}</Tag> },
          { title: '说明', dataIndex: 'change_summary' },
          { title: '时间', dataIndex: 'created_at' },
          { title: '操作', width: 120, render: (_, row) => canWrite ? (
            <Popconfirm title="回滚到该版本？" onConfirm={() => onRollback(row.id)}>
              <Button type="link" size="small">回滚</Button>
            </Popconfirm>
          ) : null },
        ]}
      />
      <Form layout="inline" style={{ marginTop: 24 }} onFinish={onSync} initialValues={{ from: 'dev', to: 'staging' }}>
        <Form.Item name="from" label="从"><Select options={envOptions} style={{ width: 120 }} /></Form.Item>
        <Form.Item name="to" label="到"><Select options={envOptions} style={{ width: 120 }} /></Form.Item>
        {canWrite && <Button htmlType="submit">同步环境</Button>}
      </Form>
      <Modal title="decK YAML" open={open} onCancel={() => setOpen(false)} onOk={() => setOpen(false)} width={720}>
        <Input.TextArea rows={16} value={yaml} readOnly />
      </Modal>
      <Modal title="导入 decK YAML" open={importOpen} onCancel={() => setImportOpen(false)} onOk={() => form.submit()} destroyOnClose>
        <Form form={form} layout="vertical" onFinish={onImport}>
          <Form.Item name="yaml" label="YAML" rules={[{ required: true }]}><Input.TextArea rows={12} /></Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
