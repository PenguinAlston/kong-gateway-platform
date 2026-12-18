import { useEffect, useState } from 'react'
import { Button, Form, Input, Modal, Popconfirm, Select, Space, Table, Tag, message } from 'antd'
import { PlusOutlined } from '@ant-design/icons'
import { errorMessage, routes, services } from '../api/client'
import { useConsole } from '../context/ConsoleContext'

const environments = [
  { value: 'dev', label: 'dev' },
  { value: 'staging', label: 'staging' },
  { value: 'prod', label: 'prod' },
]

export default function RoutesPage() {
  const [list, setList] = useState([])
  const [svcList, setSvcList] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()
  const { environment, epoch, canWrite } = useConsole()

  const load = () => {
    setLoading(true)
    Promise.all([routes.list(environment || undefined), services.list(environment || undefined)])
      .then(([routeRows, serviceRows]) => {
        setList(routeRows || [])
        setSvcList(serviceRows || [])
      })
      .catch((err) => message.error(errorMessage(err, '加载失败')))
      .finally(() => setLoading(false))
  }
  useEffect(load, [environment, epoch])

  const onCreate = async (values) => {
    try {
      await routes.create({
        ...values,
        paths: values.paths.split('\n').map((item) => item.trim()).filter(Boolean),
      })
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
      await routes.remove(id)
      message.success('已删除')
      load()
    } catch (err) {
      message.error(errorMessage(err, '删除失败'))
    }
  }

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        {canWrite && <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建路由</Button>}
      </Space>
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        size="middle"
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '环境', dataIndex: 'environment', width: 100 },
          { title: '服务', dataIndex: 'service_id' },
          { title: '路径', dataIndex: 'paths' },
          { title: '方法', dataIndex: 'methods', render: (v) => v || '全部' },
          { title: '状态', dataIndex: 'status', width: 90, render: (v) => <Tag color={v === 'active' ? 'green' : 'default'}>{v}</Tag> },
          { title: '操作', width: 100, render: (_, row) => canWrite ? (
            <Popconfirm title="确认删除？" onConfirm={() => onDelete(row.id)}>
              <Button type="link" danger size="small">删除</Button>
            </Popconfirm>
          ) : null },
        ]}
      />
      <Modal title="新建路由" open={open} onCancel={() => setOpen(false)} onOk={() => form.submit()} destroyOnClose width={640}>
        <Form form={form} layout="vertical" onFinish={onCreate} initialValues={{ environment, strip_path: true }}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="environment" label="环境"><Select options={environments} /></Form.Item>
          <Form.Item name="service_id" label="所属服务" rules={[{ required: true }]}>
            <Select options={svcList.map((item) => ({ value: item.id, label: `${item.name} (${item.environment})` }))} />
          </Form.Item>
          <Form.Item name="paths" label="路径（每行一个）" rules={[{ required: true }]}>
            <Input.TextArea rows={4} placeholder="/api/users" />
          </Form.Item>
          <Form.Item name="methods" label="方法">
            <Select mode="multiple" options={['GET', 'POST', 'PUT', 'DELETE', 'PATCH'].map((method) => ({ value: method, label: method }))} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
