import { useEffect, useState } from 'react'
import { Button, Form, Input, Modal, Popconfirm, Select, Space, Table, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { errorMessage, plugins, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'

export default function PluginsPage() {
  const [list, setList] = useState([])
  const [svcList, setSvcList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()
  const { environment, epoch, canWrite } = useConsole()

  const load = () => {
    setLoading(true)
    Promise.all([plugins.list(environment || undefined), services.list(environment || undefined)])
      .then(([pluginRows, serviceRows]) => {
        setList(pluginRows || [])
        setSvcList(serviceRows || [])
      })
      .catch((err) => message.error(errorMessage(err, '加载失败')))
      .finally(() => setLoading(false))
  }
  useEffect(load, [environment, epoch])

  const onCreate = async (values) => {
    try {
      await plugins.create({ ...values, config: values.config ? JSON.parse(values.config) : {} })
      message.success('创建成功')
      setOpen(false)
      form.resetFields()
      load()
    } catch (err) {
      message.error(errorMessage(err, '创建失败'))
    }
  }

  const onDelete = async (id) => {
    try {
      await plugins.remove(id)
      message.success('已删除')
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    }
  }

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        {canWrite && <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>启用插件</Button>}
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '插件', dataIndex: 'plugin_name' },
          { title: '来源', dataIndex: 'source', width: 90 },
          { title: '环境', dataIndex: 'environment', width: 100 },
          { title: '服务', dataIndex: 'service_id' },
          { title: '启用', dataIndex: 'enabled', width: 80, render: (v) => <Tag color={v ? 'green' : 'default'}>{v ? '是' : '否'}</Tag> },
          { title: '操作', width: 100, render: (_, row) => canWrite ? (
            <Popconfirm title="确认删除？" onConfirm={() => onDelete(row.id)}>
              <Button type="link" danger size="small">删除</Button>
            </Popconfirm>
          ) : null },
        ]}
      />
      <Modal title="启用插件" open={open} onCancel={() => setOpen(false)} onOk={() => form.submit()} destroyOnClose>
        <Form form={form} layout="vertical" onFinish={onCreate} initialValues={{ config: '{}', environment }}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="plugin_name" label="Kong 插件名" rules={[{ required: true }]}><Input placeholder="request-transformer" /></Form.Item>
          <Form.Item name="service_id" label="服务" rules={[{ required: true }]}>
            <Select options={svcList.map((item) => ({ value: item.id, label: item.name }))} />
          </Form.Item>
          <Form.Item name="environment" label="环境">
            <Select options={['dev', 'staging', 'prod'].map((item) => ({ value: item, label: item }))} />
          </Form.Item>
          <Form.Item name="config" label="配置 JSON" rules={[{ required: true }]}>
            <Input.TextArea rows={6} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
