local project = import 'brewkit/project.libsonnet';

local appIDs = [
    'orderservice',
];

local proto = [
    'api/server/orderinternal/orderinternal.proto',
    'api/client/productinternal/productinternal.proto',
    'api/client/paymentinternal/paymentinternal.proto',
];

project.project(appIDs, proto)